/*
 * TencentBlueKing is pleased to support the open source community by making
 * 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 * Copyright (C) Tencent. All rights reserved.
 * Licensed under the MIT License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 *  http://opensource.org/licenses/MIT
 *
 * Unless required by applicable law or agreed to in writing, software distributed under
 * the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 * either express or implied. See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * We undertake not to change the open source license (MIT license) applicable
 * to the current version of the project delivered to anyone in the future.
 */

package cluster

import (
	"context"
	"strings"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// WorkspaceTokenMgr 管理一个空间登记的集群 Token。
//
// 涉及的模型：cluster_tokens；列举与删除 Token 时读取 workspace_clusters
type WorkspaceTokenMgr struct {
	workspaceID string
	tokens      *TokenStore
	clusters    *WorkspaceClusterStore
}

// NewWorkspaceTokenMgr 创建空间的集群 Token 管理器
func NewWorkspaceTokenMgr(db *mongo.Database, workspaceID string) *WorkspaceTokenMgr {
	return &WorkspaceTokenMgr{
		workspaceID: workspaceID,
		tokens:      store.Of(db, TokenMeta),
		clusters:    store.Of(db, WorkspaceClusterMeta),
	}
}

// List 返回空间的集群 Token 以及各 Token 被使用的集群数量
func (m *WorkspaceTokenMgr) List(ctx context.Context) (*TokenListResult, error) {
	tokens, err := m.tokens.List(ctx, InWorkspace(m.workspaceID), store.Asc("createdAt"))
	if err != nil {
		return nil, errors.Wrapf(err, "list cluster tokens of workspace %s", m.workspaceID)
	}
	wcs, err := m.clusters.List(ctx, InWorkspace(m.workspaceID), store.SelectFields("tokenID"))
	if err != nil {
		return nil, errors.Wrapf(err, "list workspace clusters of workspace %s", m.workspaceID)
	}
	return &TokenListResult{
		Tokens:        tokens,
		ClusterCounts: lo.CountValuesBy(wcs, func(a WorkspaceCluster) string { return a.TokenID }),
	}, nil
}

// Create 新建集群 Token，空间内已有相同 Token 时返回 ErrTokenExists；空间内没有默认 Token 时设为默认
func (m *WorkspaceTokenMgr) Create(ctx context.Context, token string) (*ClusterToken, error) {
	token, err := normalizeToken(token)
	if err != nil {
		return nil, err
	}
	exists, err := m.tokens.Exists(ctx, ByFingerprint(m.workspaceID, fingerprintOf(token)))
	if err != nil {
		return nil, errors.Wrapf(err, "check cluster token duplication in workspace %s", m.workspaceID)
	}
	if exists {
		return nil, errors.Wrapf(ErrTokenExists, "workspace %s", m.workspaceID)
	}
	return m.insert(ctx, token)
}

// Replace 更换 Token 的值，使用它的集群一并生效；返回更换前后的 Token。
// 新值与空间内其他 Token 相同时返回 ErrTokenExists
func (m *WorkspaceTokenMgr) Replace(ctx context.Context, id, token string) (before, after *ClusterToken, err error) {
	if token, err = normalizeToken(token); err != nil {
		return nil, nil, err
	}
	if before, err = m.Get(ctx, id); err != nil {
		return nil, nil, err
	}
	after = lo.ToPtr(*before)
	after.Token, after.Fingerprint = token, fingerprintOf(token)
	after.Updater = auth.MustGetUser(ctx).ID
	// 只写入 fingerprint 而不写 isDefault，唯一键冲突只可能来自 Token 重复
	err = m.tokens.Update(ctx, after,
		store.ByID(before.ID), store.UpdateSelected("token", "fingerprint", "updater"))
	if err != nil {
		return nil, nil, errors.Wrapf(err, "replace cluster token %s in workspace %s", id, m.workspaceID)
	}
	return before, after, nil
}

// SetDefault 把 Token 设为空间的默认 Token。
// 并发设置时由部分唯一索引保证至多一个默认 Token，冲突方返回 ErrDefaultTokenConflict
func (m *WorkspaceTokenMgr) SetDefault(ctx context.Context, id string) (*ClusterToken, error) {
	target, err := m.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if target.IsDefault {
		return target, nil
	}
	previous, err := m.tokens.List(ctx, DefaultToken(m.workspaceID))
	if err != nil {
		return nil, errors.Wrapf(err, "get default cluster token of workspace %s", m.workspaceID)
	}
	_, err = m.tokens.UpdateMany(ctx, map[string]any{"isDefault": false},
		DefaultToken(m.workspaceID), store.KeepUpdatedAt())
	if err != nil {
		return nil, errors.Wrapf(err, "unset default cluster token of workspace %s", m.workspaceID)
	}
	err = m.tokens.Update(ctx, map[string]any{"isDefault": true}, store.ByID(target.ID), store.KeepUpdatedAt())
	if errors.Is(err, store.ErrDuplicate) {
		// 并发设置的一方已成为默认 Token，不能再恢复原来的
		return nil, errors.Wrapf(ErrDefaultTokenConflict, "workspace %s", m.workspaceID)
	}
	if err != nil {
		m.restoreDefault(ctx, previous)
		return nil, errors.Wrapf(err, "set default cluster token %s in workspace %s", id, m.workspaceID)
	}
	target.IsDefault = true
	return target, nil
}

// restoreDefault 设置默认 Token 失败后，恢复原来的默认 Token；失败只记录日志
func (m *WorkspaceTokenMgr) restoreDefault(ctx context.Context, previous []ClusterToken) {
	for _, t := range previous {
		err := m.tokens.Update(ctx, map[string]any{"isDefault": true}, store.ByID(t.ID), store.KeepUpdatedAt())
		if err != nil {
			log.Errorf(ctx, "restore default cluster token %s of workspace %s: %v", t.ID.Hex(), m.workspaceID, err)
		}
	}
}

// Delete 删除 Token，仍有集群使用时返回 TokenInUseError。删除默认 Token 后空间没有默认 Token
func (m *WorkspaceTokenMgr) Delete(ctx context.Context, id string) (*ClusterToken, error) {
	t, err := m.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	wcs, err := m.clusters.List(ctx, ByToken(m.workspaceID, id),
		store.Asc("createdAt"), store.SelectFields("clusterID", "clusterName"))
	if err != nil {
		return nil, errors.Wrapf(err, "list clusters using cluster token %s", id)
	}
	if len(wcs) > 0 {
		return nil, &TokenInUseError{Clusters: lo.Map(wcs, func(a WorkspaceCluster, _ int) ClusterRef {
			return ClusterRef{ClusterID: a.ClusterID, ClusterName: a.ClusterName}
		})}
	}
	if err = m.tokens.Delete(ctx, store.ByID(t.ID)); err != nil {
		return nil, errors.Wrapf(err, "delete cluster token %s in workspace %s", id, m.workspaceID)
	}
	return t, nil
}

// Get 返回空间内的 Token，不存在时返回 ErrTokenNotFound
func (m *WorkspaceTokenMgr) Get(ctx context.Context, id string) (*ClusterToken, error) {
	opt, err := TokenByID(m.workspaceID, id)
	if err != nil {
		return nil, err
	}
	t, err := m.tokens.Get(ctx, opt)
	if err != nil {
		return nil, errors.Wrapf(err, "get cluster token %s in workspace %s", id, m.workspaceID)
	}
	return t, nil
}

// insert 写入新 Token，空间内没有默认 Token 时设为默认
func (m *WorkspaceTokenMgr) insert(ctx context.Context, token string) (*ClusterToken, error) {
	hasDefault, err := m.tokens.Exists(ctx, DefaultToken(m.workspaceID))
	if err != nil {
		return nil, errors.Wrapf(err, "check default cluster token of workspace %s", m.workspaceID)
	}
	username := auth.MustGetUser(ctx).ID
	t := &ClusterToken{
		WorkspaceID: m.workspaceID,
		Token:       token,
		Fingerprint: fingerprintOf(token),
		IsDefault:   !hasDefault,
		Creator:     username,
		Updater:     username,
	}
	err = m.tokens.Create(ctx, t)
	if t.IsDefault && errors.Is(err, store.ErrDuplicate) {
		// 冲突可能来自并发创建的默认 Token，不设默认再试一次；仍冲突则是 Token 重复
		t.ID, t.IsDefault = bson.NilObjectID, false
		err = m.tokens.Create(ctx, t)
	}
	if err != nil {
		return nil, errors.Wrapf(err, "create cluster token in workspace %s", m.workspaceID)
	}
	return t, nil
}

// CountClusters 返回使用 Token 的空间集群数量
func (m *WorkspaceTokenMgr) CountClusters(ctx context.Context, id string) (int, error) {
	n, err := m.clusters.Count(ctx, ByToken(m.workspaceID, id))
	if err != nil {
		return 0, errors.Wrapf(err, "count clusters using cluster token %s", id)
	}
	return int(n), nil
}

// getOrCreate 返回 Token 引用指向的 Token，新 Token 与已有 Token 相同时复用已有 Token；
// created 表示 Token 是否为本次新建的。ref 须已经过 normalizeRef
func (m *WorkspaceTokenMgr) getOrCreate(ctx context.Context, ref TokenRef) (t *ClusterToken, created bool, err error) {
	if ref.TokenID != "" {
		t, err = m.Get(ctx, ref.TokenID)
		return t, false, err
	}
	byFingerprint := ByFingerprint(m.workspaceID, fingerprintOf(ref.Token))
	t, err = m.tokens.Get(ctx, byFingerprint)
	if err == nil {
		return t, false, nil
	}
	if !errors.Is(err, ErrTokenNotFound) {
		return nil, false, errors.Wrapf(err, "get cluster token by fingerprint in workspace %s", m.workspaceID)
	}
	t, err = m.insert(ctx, ref.Token)
	if errors.Is(err, ErrTokenExists) {
		// 并发登记了相同的 Token
		if t, err = m.tokens.Get(ctx, byFingerprint); err != nil {
			return nil, false, errors.Wrapf(err, "get cluster token by fingerprint in workspace %s", m.workspaceID)
		}
		return t, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return t, true, nil
}

// discard 删除接入或更换失败时新建的 Token；Token 已被并发请求复用时保留。失败只记录日志
func (m *WorkspaceTokenMgr) discard(ctx context.Context, t *ClusterToken) {
	_, err := m.Delete(ctx, t.ID.Hex())
	var inUse *TokenInUseError
	if err == nil || errors.As(err, &inUse) || errors.Is(err, ErrTokenNotFound) {
		return
	}
	log.Errorf(ctx, "discard cluster token %s of workspace %s: %v", t.ID.Hex(), m.workspaceID, err)
}

// ensureExists 校验 Token 仍然存在，与删除 Token 并发时返回 ErrTokenNotFound
func (m *WorkspaceTokenMgr) ensureExists(ctx context.Context, id bson.ObjectID) error {
	exists, err := m.tokens.Exists(ctx, store.Combine(InWorkspace(m.workspaceID), store.ByID(id)))
	if err != nil {
		return errors.Wrapf(err, "check cluster token %s", id.Hex())
	}
	if !exists {
		return errors.Wrapf(ErrTokenNotFound, "cluster token %s was deleted concurrently", id.Hex())
	}
	return nil
}

func normalizeRef(ref TokenRef) (TokenRef, error) {
	ref.TokenID = strings.TrimSpace(ref.TokenID)
	switch {
	case ref.TokenID != "" && strings.TrimSpace(ref.Token) == "":
		return TokenRef{TokenID: ref.TokenID}, nil
	case ref.TokenID == "" && ref.Token != "":
		token, err := normalizeToken(ref.Token)
		return TokenRef{Token: token}, err
	default:
		return TokenRef{}, ErrTokenRefInvalid
	}
}
