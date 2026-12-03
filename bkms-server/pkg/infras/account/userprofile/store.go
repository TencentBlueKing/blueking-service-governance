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

package userprofile

import (
	"context"

	"github.com/go-playground/validator/v10"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var validate = validator.New(validator.WithRequiredStructEnabled())

// ErrUsernameBoundToOtherTenant 表示用户名已归属于其他租户，本地不允许将同一用户名改绑到新租户。
var ErrUsernameBoundToOtherTenant = errors.New("username already bound to another tenant")

// Store 用户资料存储
type Store = store.GenericStore[Profile]

// Meta 用户资料的存储元数据，写入完整文档前会校验必填字段。
//
// 索引（由 golang-migrate 维护）：
// - 唯一：username（idx_username，蓝鲸用户名全局唯一，同时支撑按用户名查询）
// - 普通：tenantID_1（租户集合标准索引）
var Meta = store.Meta[Profile]{
	Collection:   "account_user_profiles",
	TenantScoped: true,
	BeforeSave:   []func(*Profile) error{validateProfile},
}

func validateProfile(p *Profile) error {
	return errors.Wrap(validate.Struct(p), "user profile validation failed")
}

// ByUsername 按蓝鲸用户名匹配用户资料。
func ByUsername(username string) store.Opt {
	return store.Where("username", username)
}

// Upsert 在指定租户下写入或刷新用户资料并返回持久化后的完整 Profile。
// timeZone 为空时不覆盖库中已有的时区值。
func Upsert(ctx context.Context, db *mongo.Database, tenantID, username, timeZone string) (*Profile, error) {
	s := store.Of(db, Meta)
	profile := &Profile{
		Username: username,
		TimeZone: timeZone,
	}
	opts := []store.Opt{ByUsername(username), store.TenantOf(tenantID)}
	if timeZone == "" {
		opts = append(opts, store.UpdateOmit("timeZone"))
	}

	// MongoDB 并发 upsert 命中唯一索引（idx_username）时可能首次报 ErrDuplicate，重试一次即可走更新分支；
	// 若重试后仍报 ErrDuplicate，则说明用户名已被其他租户占用，交由上层处理。
	_, err := s.Upsert(ctx, profile, opts...)
	if errors.Is(err, store.ErrDuplicate) {
		_, err = s.Upsert(ctx, profile, opts...)
	}
	if err != nil {
		return nil, errors.Wrapf(err, "upsert user profile %s in tenant %s", username, tenantID)
	}

	stored, err := s.Get(ctx, ByUsername(username), store.TenantOf(tenantID))
	if err != nil {
		return nil, errors.Wrapf(err, "get upserted user profile %s in tenant %s", username, tenantID)
	}
	return stored, nil
}

// Sync 将认证上游解析出的用户资料按需同步到本地存储：
//   - 若本地已有该用户且所属租户不同，返回 ErrUsernameBoundToOtherTenant；
//   - 若本地已有该用户且租户、时区均无需变更（含上游未返回时区），直接返回已有记录以避免写放大；
//   - 仅在首次记录或时区发生变更时调用 Upsert 落库。
func Sync(ctx context.Context, db *mongo.Database, tenantID, username, timeZone string) (*Profile, error) {
	if tenantID == "" {
		return nil, errors.Wrapf(store.ErrTenantIDRequired, "sync user profile %s", username)
	}

	existing, err := GetByUsername(ctx, db, username)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	if err == nil {
		if existing.TenantID != tenantID {
			return nil, boundToOtherTenantErr(username, existing.TenantID, tenantID)
		}
		if timeZone == "" || existing.TimeZone == timeZone {
			return existing, nil
		}
	}

	profile, err := Upsert(ctx, db, tenantID, username, timeZone)
	if err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			if conflictErr := checkCrossTenantConflict(ctx, db, tenantID, username); conflictErr != nil {
				return nil, conflictErr
			}
		}
		return nil, err
	}
	return profile, nil
}

func checkCrossTenantConflict(ctx context.Context, db *mongo.Database, targetTenantID, username string) error {
	existing, err := GetByUsername(ctx, db, username)
	if err == nil && existing.TenantID != targetTenantID {
		return boundToOtherTenantErr(username, existing.TenantID, targetTenantID)
	}
	return nil
}

func boundToOtherTenantErr(username, existingTenantID, targetTenantID string) error {
	return errors.Wrapf(
		ErrUsernameBoundToOtherTenant,
		"username %s belongs to tenant %s, cannot bind to tenant %s",
		username,
		existingTenantID,
		targetTenantID,
	)
}

// GetByUsername 跨租户按用户名查询用户资料。
func GetByUsername(ctx context.Context, db *mongo.Database, username string) (*Profile, error) {
	profile, err := store.Of(db, Meta).Get(ctx, ByUsername(username), store.TenantAll())
	if err != nil {
		return nil, errors.Wrapf(err, "get user profile %s", username)
	}
	return profile, nil
}
