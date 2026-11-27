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

package basicauth

// mergeCredential 由传入的账号密码与已保存的凭证确定新凭证，返回 nil 表示匿名访问：
//   - 账号密码都为空：匿名
//   - 只填账号且与已保存的相同：沿用已保存的凭证
//   - 只填账号且未保存过或已修改：需要填写密码
//   - 填写了密码：使用传入的账号密码，账号不能为空
func mergeCredential(saved *Credential, username, password string) (*Credential, error) {
	switch {
	case password != "":
		if username == "" {
			return nil, ErrUsernameRequired
		}
		return &Credential{Username: username, Password: password}, nil
	case username == "":
		return nil, nil
	case saved != nil && saved.Username == username:
		return saved, nil
	default:
		return nil, ErrPasswordRequired
	}
}
