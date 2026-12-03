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

// Store 用户资料存储
type Store = store.GenericStore[Profile]

// Meta 用户资料的存储元数据，写入完整文档前会校验必填字段。
//
// 索引（由 golang-migrate 维护）：
// - 唯一：username（idx_username，蓝鲸用户名全局唯一，同时支撑按用户名查询）
// - 普通：tenantID_1（租户集合标准索引）
var Meta = store.Meta[Profile]{
	Collection:   "account_users",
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

	var err error
	for attempt := 0; ; attempt++ {
		_, err = s.Upsert(ctx, profile, opts...)
		if err == nil || !errors.Is(err, store.ErrDuplicate) || attempt > 0 {
			break
		}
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

// GetByUsername 跨租户按用户名查询用户资料。
func GetByUsername(ctx context.Context, db *mongo.Database, username string) (*Profile, error) {
	profile, err := store.Of(db, Meta).Get(ctx, ByUsername(username), store.TenantAll())
	if err != nil {
		return nil, errors.Wrapf(err, "get user profile %s", username)
	}
	return profile, nil
}
