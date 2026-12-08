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

package releasestrategy

import (
	"slices"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
)

// ErrBuiltinStrategyReadOnly 平台内置发布策略不可修改或删除
var ErrBuiltinStrategyReadOnly = errors.New("builtin release strategy cannot be modified or deleted")

var (
	// BuiltinStrategyIDThreeBatch 是 3 批内置发布策略的固定 ID。
	BuiltinStrategyIDThreeBatch = bson.ObjectID{11: 3}
	// BuiltinStrategyIDFourBatch 是 4 批内置发布策略的固定 ID。
	BuiltinStrategyIDFourBatch = bson.ObjectID{11: 4}
	// BuiltinStrategyIDFiveBatch 是 5 批内置发布策略的固定 ID。
	BuiltinStrategyIDFiveBatch = bson.ObjectID{11: 5}
)

// builtinStrategies 平台内置发布策略，所有空间可见且只读，按批次数升序。
//
// ID 只有最后一个字节非 0（取值为批次数）：生成的 ObjectID 前 4 字节是创建时间，不会与之冲突。
// ID 是部署请求和部署快照引用的契约，发布后不能修改或复用；调整批次内容时保持 ID 不变。
// Name 是英文原文，展示时由 serializer 按 ID 翻译。
var builtinStrategies = []ReleaseStrategy{
	{
		ID:   BuiltinStrategyIDThreeBatch,
		Name: i18n.Msg("Three-batch gray release (1 pod, 50%, full)"),
		Batches: []Batch{
			{Target: "1", PauseMode: PauseModePermanent},
			{Target: "50%", PauseMode: PauseModeDuration, PauseSeconds: 30},
			{Target: "100%", PauseMode: PauseModeNone},
		},
	},
	{
		ID:   BuiltinStrategyIDFourBatch,
		Name: i18n.Msg("Four-batch gray release (1 pod, 33%, 66%, full)"),
		Batches: []Batch{
			{Target: "1", PauseMode: PauseModePermanent},
			{Target: "33%", PauseMode: PauseModeDuration, PauseSeconds: 30},
			{Target: "66%", PauseMode: PauseModeDuration, PauseSeconds: 30},
			{Target: "100%", PauseMode: PauseModeNone},
		},
	},
	{
		ID:   BuiltinStrategyIDFiveBatch,
		Name: i18n.Msg("Five-batch gray release (1 pod, 25%, 50%, 75%, full)"),
		Batches: []Batch{
			{Target: "1", PauseMode: PauseModePermanent},
			{Target: "25%", PauseMode: PauseModeDuration, PauseSeconds: 30},
			{Target: "50%", PauseMode: PauseModeDuration, PauseSeconds: 30},
			{Target: "75%", PauseMode: PauseModeDuration, PauseSeconds: 30},
			{Target: "100%", PauseMode: PauseModeNone},
		},
	},
}

// BuiltinStrategies 返回平台内置发布策略的副本，按批次数升序
func BuiltinStrategies() []ReleaseStrategy {
	return lo.Map(builtinStrategies, func(s ReleaseStrategy, _ int) ReleaseStrategy {
		s.Batches = slices.Clone(s.Batches)
		return s
	})
}

// IsBuiltin 判断策略是否为平台内置策略
func (s ReleaseStrategy) IsBuiltin() bool {
	_, ok := getBuiltinStrategy(s.ID.Hex())
	return ok
}

// BuiltinStrategyName 返回内置策略的名称原文，id 不是内置策略时返回 false
func BuiltinStrategyName(id string) (string, bool) {
	s, ok := getBuiltinStrategy(id)
	if !ok {
		return "", false
	}
	return s.Name, true
}

// CheckNotBuiltinName 名称与任一语言下内置策略的名称相同时返回 ErrStrategyNameConflict
func CheckNotBuiltinName(name string) error {
	builtin := lo.ContainsBy(builtinStrategies, func(s ReleaseStrategy) bool {
		return lo.Contains(i18n.Translations(s.Name), name)
	})
	if builtin {
		return errors.Wrapf(ErrStrategyNameConflict, "name %q is used by a builtin release strategy", name)
	}
	return nil
}

// getBuiltinStrategy 按 ID 查找平台内置策略，返回副本
func getBuiltinStrategy(id string) (*ReleaseStrategy, bool) {
	for _, s := range BuiltinStrategies() {
		if s.ID.Hex() == id {
			return &s, true
		}
	}
	return nil, false
}
