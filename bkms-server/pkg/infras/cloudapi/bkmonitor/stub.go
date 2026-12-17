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

package bkmonitor

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
)

const (
	stubDefaultUserGroupID      int64 = 1001
	stubDefaultUserGroupName          = "【APM】stub-env-prod 告警组"
	stubDefaultUserGroupBkBizID int64 = -2001
)

// stubApmApps 本地开发时返回的固定 APM 应用列表
var stubApmApps = []*ApmApp{
	{
		ID:                 1001,
		Token:              "stub-apm-token-001",
		BkBizID:            100001,
		AppName:            "stub-env-prod",
		Description:        "test",
		MetricConfig:       &OTLPConfig{BkDataID: 10001},
		TraceConfig:        &OTLPConfig{BkDataID: 10002},
		LogConfig:          &OTLPConfig{BkDataID: 10003},
		IsEnabledMetric:    true,
		IsEnabledTrace:     true,
		IsEnabledLog:       true,
		IsEnabledProfiling: false,
		Creator:            "stub-user",
		CreatedAt:          "2026-01-01 00:00:00",
	},
	{
		ID:                 1002,
		Token:              "stub-apm-token-002",
		BkBizID:            100001,
		AppName:            "stub-env-staging",
		Description:        "test",
		MetricConfig:       &OTLPConfig{BkDataID: 20001},
		TraceConfig:        &OTLPConfig{BkDataID: 20002},
		IsEnabledMetric:    true,
		IsEnabledTrace:     true,
		IsEnabledLog:       false,
		IsEnabledProfiling: false,
		Creator:            "stub-user",
		CreatedAt:          "2026-01-02 00:00:00",
	},
}

// stubDynamicApps 动态创建的 APM 应用列表（进程级共享），用于保证 CreateApmApp/GetOrCreate
// 创建的 APM 能被后续 ListApmApp 调用找到。
var (
	// stubDynamicApps 保存运行期间动态创建的 APM 应用
	stubDynamicApps []*ApmApp
	// stubDynamicAppsMu 用于保护并发读写
	stubDynamicAppsMu sync.Mutex

	stubUserGroups   = newDefaultStubUserGroups()
	stubUserGroupsMu sync.Mutex
)

func newDefaultStubUserGroups() map[int64]*UserGroupDetail {
	return map[int64]*UserGroupDetail{
		stubDefaultUserGroupID: newStubUserGroupDetail(
			stubDefaultUserGroupID,
			stubDefaultUserGroupBkBizID,
			stubDefaultUserGroupName,
		),
	}
}

// ResetStubStateForTest resets process-wide stub state for tests.
func ResetStubStateForTest() {
	stubDynamicAppsMu.Lock()
	stubDynamicApps = nil
	stubDynamicAppsMu.Unlock()

	stubApmApps[0].IsEnabledMetric = true
	stubApmApps[0].IsEnabledTrace = true
	stubApmApps[0].IsEnabledLog = true
	stubApmApps[0].IsEnabledProfiling = false
	stubApmApps[1].IsEnabledMetric = true
	stubApmApps[1].IsEnabledTrace = true
	stubApmApps[1].IsEnabledLog = false
	stubApmApps[1].IsEnabledProfiling = false

	stubUserGroupsMu.Lock()
	stubUserGroups = newDefaultStubUserGroups()
	stubUserGroupsMu.Unlock()

	stubDisabledSpaces.Clear()
}

// StubClient 测试用的蓝鲸监控 API 客户端实现，返回模拟数据
type StubClient struct {
	operator string
}

// NewStub 创建 StubClient
func NewStub(operator string) *StubClient {
	return &StubClient{operator: operator}
}

// CreateApmApp 模拟创建 APM 应用
func (s *StubClient) CreateApmApp(
	ctx context.Context,
	bkBizID int64,
	bcsProjectCode, envName, description, operator, workspaceID string,
) (*ApmApp, error) {
	log.Infof(ctx, "Stub: CreateApmApp request: bkBizID=%d, project=%s, env=%s, operator=%s",
		bkBizID, bcsProjectCode, envName, operator)

	app := &ApmApp{
		ID:                 time.Now().UnixMilli(),
		Token:              fmt.Sprintf("stub-token-%s-%d", envName, time.Now().Unix()),
		BkBizID:            bkBizID,
		AppName:            envName,
		Description:        description,
		IsEnabledMetric:    true,
		IsEnabledTrace:     true,
		IsEnabledLog:       true,
		IsEnabledProfiling: false,
		Creator:            operator,
		CreatedAt:          time.Now().Format("2006-01-02 15:04:05"),
	}

	// 将动态创建的 APM 追加到共享列表，确保 ListApmApp 能找到
	stubDynamicAppsMu.Lock()
	stubDynamicApps = append(stubDynamicApps, app)
	stubDynamicAppsMu.Unlock()

	return app, nil
}

// GetApmApp 模拟获取 APM 应用详情
func (s *StubClient) GetApmApp(ctx context.Context, bkBizID, apmAppID int64, envName string) (*ApmApp, error) {
	log.Infof(ctx, "Stub: GetApmApp request: bkBizID=%d, apmAppID=%d, envName=%s", bkBizID, apmAppID, envName)

	for _, app := range s.allApps() {
		if (apmAppID > 0 && app.ID == apmAppID) || (envName != "" && app.AppName == envName) {
			return app, nil
		}
	}

	// 默认返回第一个
	return stubApmApps[0], nil
}

// GetOrCreate 模拟获取或创建 APM 应用
func (s *StubClient) GetOrCreate(
	ctx context.Context,
	bkBizID int64,
	bcsProjectCode, envName, description, operator, workspaceID string,
) (*ApmApp, error) {
	log.Infof(ctx, "Stub: GetOrCreate request: bkBizID=%d, envName=%s", bkBizID, envName)

	for _, app := range s.allApps() {
		if app.AppName == envName {
			return app, nil
		}
	}

	return s.CreateApmApp(ctx, bkBizID, bcsProjectCode, envName, description, operator, workspaceID)
}

// ListApmApp 模拟列出 APM 应用
func (s *StubClient) ListApmApp(ctx context.Context, bkBizID int64) ([]*ApmApp, error) {
	log.Infof(ctx, "Stub: ListApmApp request: bkBizID=%d", bkBizID)
	return s.allApps(), nil
}

// StartApmApplication 模拟开启 APM 应用数据上报
func (s *StubClient) StartApmApplication(ctx context.Context, req *SwitchApmApplicationReq) error {
	return s.switchApmApplication(ctx, req, true)
}

// StopApmApplication 模拟关闭 APM 应用数据上报
func (s *StubClient) StopApmApplication(ctx context.Context, req *SwitchApmApplicationReq) error {
	return s.switchApmApplication(ctx, req, false)
}

func (s *StubClient) switchApmApplication(
	ctx context.Context,
	req *SwitchApmApplicationReq,
	enabled bool,
) error {
	log.Infof(ctx, "Stub: switch APM telemetry: appName=%s, type=%s, enabled=%v",
		req.AppName, req.Type, enabled)
	if err := Validate(req); err != nil {
		return err
	}

	stubDynamicAppsMu.Lock()
	defer stubDynamicAppsMu.Unlock()
	for _, app := range append(append([]*ApmApp{}, stubApmApps...), stubDynamicApps...) {
		if app.AppName != req.AppName {
			continue
		}
		switch req.Type {
		case "metric":
			app.IsEnabledMetric = enabled
		case "log":
			app.IsEnabledLog = enabled
		case "trace":
			app.IsEnabledTrace = enabled
		case "profiling":
			app.IsEnabledProfiling = enabled
		}
		return nil
	}
	return fmt.Errorf("APM app %q not found", req.AppName)
}

// UpdateApmServiceConfig 模拟更新 APM 服务配置
func (s *StubClient) UpdateApmServiceConfig(ctx context.Context, req *UpdateApmServiceConfigReq) error {
	log.Infof(
		ctx,
		"Stub: UpdateApmServiceConfig request: bkBizID=%d, appName=%s, serviceName=%s, owners=%v, k8sRelations=%v",
		req.BkBizID,
		req.AppName,
		req.ServiceName,
		req.Owners,
		req.IncrementalK8sRelations,
	)
	return nil
}

// allApps 返回固定列表 + 动态创建列表的合集
func (s *StubClient) allApps() []*ApmApp {
	stubDynamicAppsMu.Lock()
	defer stubDynamicAppsMu.Unlock()
	result := make([]*ApmApp, 0, len(stubApmApps)+len(stubDynamicApps))
	result = append(result, stubApmApps...)
	result = append(result, stubDynamicApps...)
	return result
}

func resolveStubBkBizID(bkBizIDs []int64) int64 {
	if len(bkBizIDs) > 0 {
		return bkBizIDs[0]
	}
	return stubDefaultUserGroupBkBizID
}

// extractStubUsers 从值班编排中提取用户组详情页所需的扁平用户列表。
// 真实接口里，同一个用户可能同时出现在 arrange.Users 与 arrange.DutyUsers 中，
// 或者出现在多个编排片段里；stub 侧需要把这些来源统一拍平并按 type+id 去重，
// 以便返回稳定的 Users 字段，避免测试因重复用户产生噪音或与线上行为不一致。
func extractStubUsers(arranges []DutyArrange) []UserGroupUser {
	if len(arranges) == 0 {
		return nil
	}

	users := make([]UserGroupUser, 0)
	seen := make(map[string]struct{})
	appendUser := func(user UserGroupUser) {
		key := user.Type + "\x00" + user.ID
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		users = append(users, user)
	}

	for _, arrange := range arranges {
		for _, user := range arrange.Users {
			appendUser(user)
		}
		for _, group := range arrange.DutyUsers {
			for _, user := range group {
				appendUser(user)
			}
		}
	}

	if len(users) == 0 {
		return nil
	}
	return users
}

func newStubUserGroupDetail(id, bkBizID int64, name string) *UserGroupDetail {
	return &UserGroupDetail{
		UserGroup: UserGroup{
			ID:      id,
			Name:    name,
			BkBizID: bkBizID,
		},
	}
}

func ensureStubUserGroupLocked(id int64) *UserGroupDetail {
	detail, ok := stubUserGroups[id]
	if ok {
		return detail
	}

	detail = newStubUserGroupDetail(id, stubDefaultUserGroupBkBizID, stubDefaultUserGroupName)
	stubUserGroups[id] = detail
	return detail
}

func cloneStubUserGroupDetail(detail *UserGroupDetail) *UserGroupDetail {
	if detail == nil {
		return nil
	}
	result := *detail
	if detail.DutyArranges != nil {
		result.DutyArranges = make([]DutyArrange, len(detail.DutyArranges))
		copy(result.DutyArranges, detail.DutyArranges)
	}
	if detail.AlertNotice != nil {
		result.AlertNotice = make([]AlertNotice, len(detail.AlertNotice))
		copy(result.AlertNotice, detail.AlertNotice)
	}
	if detail.ActionNotice != nil {
		result.ActionNotice = make([]ActionNotice, len(detail.ActionNotice))
		copy(result.ActionNotice, detail.ActionNotice)
	}
	if detail.DutyRules != nil {
		result.DutyRules = make([]int64, len(detail.DutyRules))
		copy(result.DutyRules, detail.DutyRules)
	}
	return &result
}

// GetMetadataSpaceDetail 模拟获取空间详情
func (s *StubClient) GetMetadataSpaceDetail(ctx context.Context, bcsProjectCode string) (*Space, error) {
	log.Infof(ctx, "Stub: GetMetadataSpaceDetail request: bcsProjectCode=%s", bcsProjectCode)
	status := SpaceStatusNormal
	if _, disabled := stubDisabledSpaces.Load(bcsProjectCode); disabled {
		status = SpaceStatusDisabled
	}
	return &Space{
		ID:          -100001,
		SpaceTypeID: "bkci",
		SpaceID:     bcsProjectCode,
		SpaceCode:   "stub0001stub0001stub0001stub0001",
		SpaceName:   "Stub 项目",
		SpaceUid:    fmt.Sprintf("bkci__%s", bcsProjectCode),
		IsBcsValid:  true,
		Status:      status,
		Creator:     "stub-user",
		CreatedAt:   "2026-01-01 00:00:00",
	}, nil
}

// stubDisabledSpaces 记录被停用的空间（key 为 bcsProjectCode），未记录的空间视为正常
var stubDisabledSpaces sync.Map

// SetBkmsSpaceStatus 模拟设置空间启停状态，GetMetadataSpaceDetail 会返回对应状态
func (s *StubClient) SetBkmsSpaceStatus(ctx context.Context, bcsProjectCode, status string) error {
	log.Infof(ctx, "Stub: SetBkmsSpaceStatus request: bcsProjectCode=%s, status=%s", bcsProjectCode, status)
	if status == SpaceStatusDisabled {
		stubDisabledSpaces.Store(bcsProjectCode, struct{}{})
	} else {
		stubDisabledSpaces.Delete(bcsProjectCode)
	}
	return nil
}

// SearchUserGroups 模拟查询告警组列表
func (s *StubClient) SearchUserGroups(ctx context.Context, req *SearchUserGroupsReq) ([]*UserGroup, error) {
	log.Infof(ctx, "Stub: SearchUserGroups request: bkBizIDs=%v", req.BkBizIDs)
	bkBizID := resolveStubBkBizID(req.BkBizIDs)
	stubUserGroupsMu.Lock()
	defer stubUserGroupsMu.Unlock()
	ensureStubUserGroupLocked(stubDefaultUserGroupID)

	ids := make([]int64, 0, len(stubUserGroups))
	for id := range stubUserGroups {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	results := make([]*UserGroup, 0, len(ids))
	for _, id := range ids {
		detail := stubUserGroups[id]
		detail.BkBizID = bkBizID
		results = append(results, &UserGroup{
			ID:      detail.ID,
			Name:    detail.Name,
			BkBizID: detail.BkBizID,
		})
	}
	return results, nil
}

// SearchUserGroupDetail 模拟查询告警组详情
func (s *StubClient) SearchUserGroupDetail(
	ctx context.Context,
	req *SearchUserGroupDetailReq,
) (*UserGroupDetail, error) {
	log.Infof(ctx, "Stub: SearchUserGroupDetail request: id=%d", req.ID)
	stubUserGroupsMu.Lock()
	defer stubUserGroupsMu.Unlock()
	return cloneStubUserGroupDetail(ensureStubUserGroupLocked(req.ID)), nil
}

// SaveUserGroup 模拟保存告警组
func (s *StubClient) SaveUserGroup(ctx context.Context, req *SaveUserGroupReq) (*UserGroupDetail, error) {
	log.Infof(ctx, "Stub: SaveUserGroup request: bkBizID=%d, name=%s", req.BkBizID, req.Name)
	// req.ID 为空表示“创建新告警组”，非空表示“更新已有告警组并沿用原 ID”。
	// 这里先解析出目标 ID；若最终仍为 0，则在下面走 stub 的默认分配逻辑。
	var groupID int64
	if req.ID != nil {
		groupID = *req.ID
	}
	detail := &UserGroupDetail{
		UserGroup: UserGroup{
			ID:            groupID,
			Name:          req.Name,
			BkBizID:       req.BkBizID,
			NeedDuty:      req.NeedDuty,
			Channels:      req.Channels,
			Desc:          req.Desc,
			Timezone:      req.Timezone,
			Users:         extractStubUsers(req.DutyArranges),
			DeleteAllowed: true,
			EditAllowed:   true,
			ConfigSource:  "UI",
			MentionList:   req.MentionList,
			MentionType:   req.MentionType,
		},
		AlertNotice:  req.AlertNotice,
		ActionNotice: req.ActionNotice,
		DutyArranges: req.DutyArranges,
		DutyRules:    req.DutyRules,
		DutyNotice:   req.DutyNotice,
		Path:         req.Path,
	}
	if detail.ID == 0 {
		detail.ID = stubDefaultUserGroupID
	}
	stubUserGroupsMu.Lock()
	defer stubUserGroupsMu.Unlock()
	stubUserGroups[detail.ID] = detail
	return cloneStubUserGroupDetail(detail), nil
}

// DeleteUserGroup 模拟删除告警组
func (s *StubClient) DeleteUserGroup(ctx context.Context, req *DeleteUserGroupReq) error {
	log.Infof(ctx, "Stub: DeleteUserGroup request: bkBizIDs=%v, ids=%v", req.BkBizIDs, req.IDs)
	stubUserGroupsMu.Lock()
	defer stubUserGroupsMu.Unlock()
	for _, id := range req.IDs {
		delete(stubUserGroups, id)
	}
	return nil
}

// TimeSeriesUnifyQuery 统一时序数据查询
func (s *StubClient) TimeSeriesUnifyQuery(
	ctx context.Context,
	req *TimeSeriesUnifyQueryReq,
) (*TimeSeriesUnifyQueryResp, error) {
	log.Infof(ctx, "Stub: TimeSeriesUnifyQuery request: %v", req)

	return &TimeSeriesUnifyQueryResp{
		Series: []TimeSeriesData{
			{
				MetricField: "test_metric",
			},
		},
	}, nil
}

// SearchAlarmStrategy 模拟查询告警策略列表
func (s *StubClient) SearchAlarmStrategy(
	ctx context.Context,
	req *SearchAlarmStrategyReq,
) (*SearchAlarmStrategyResp, error) {
	log.Infof(ctx, "Stub: SearchAlarmStrategy request: bk_biz_id=%d", req.BkBizID)

	return &SearchAlarmStrategyResp{
		StrategyConfigList: []AlarmStrategyItem{
			{
				ID:        10001,
				BkBizID:   req.BkBizID,
				Name:      "stub-cpu-usage-high",
				Source:    "bkms",
				Scenario:  "kubernetes",
				IsEnabled: true,
			},
		},
		Total: 1,
	}, nil
}

// SaveAlarmStrategy 模拟创建或更新告警策略
func (s *StubClient) SaveAlarmStrategy(
	ctx context.Context,
	req *SaveAlarmStrategyReq,
) (*SaveAlarmStrategyResp, error) {
	log.Infof(ctx, "Stub: SaveAlarmStrategy request: bk_biz_id=%d, name=%s", req.BkBizID, req.Name)

	strategyID := req.ID
	if strategyID == 0 {
		strategyID = time.Now().UnixMilli()
	}

	return &SaveAlarmStrategyResp{
		ID:      strategyID,
		BkBizID: req.BkBizID,
		Name:    req.Name,
	}, nil
}

// SwitchAlarmStrategy 模拟批量启停告警策略
func (s *StubClient) SwitchAlarmStrategy(ctx context.Context, req *SwitchAlarmStrategyReq) error {
	log.Infof(ctx, "Stub: SwitchAlarmStrategy request: bk_biz_id=%d, ids=%v, is_enabled=%v",
		req.BkBizID, req.IDs, req.IsEnabled)
	return nil
}

// DeleteAlarmStrategy 模拟批量删除告警策略
func (s *StubClient) DeleteAlarmStrategy(ctx context.Context, req *DeleteAlarmStrategyReq) error {
	log.Infof(ctx, "Stub: DeleteAlarmStrategy request: bk_biz_id=%d, ids=%v", req.BkBizID, req.IDs)
	return nil
}

// SearchAlert 模拟查询告警事件列表
func (s *StubClient) SearchAlert(ctx context.Context, req *SearchAlertReq) (*SearchAlertResp, error) {
	log.Infof(ctx, "Stub: SearchAlert request: bk_biz_ids=%v", req.BkBizIDs)

	return &SearchAlertResp{
		Alerts: []AlertEvent{
			{
				ID:           "stub-alert-001",
				EventID:      "stub-event-001",
				AlertName:    "CPU 使用率过高",
				Assignee:     []string{"stub-owner"},
				Status:       "ABNORMAL",
				Severity:     2,
				Description:  "CPU usage exceeds 80%",
				StrategyID:   10001,
				StrategyName: "stub-cpu-usage-high",
				TargetType:   "pod",
				Target:       "stub-pod-1",
				Dimensions:   []map[string]any{{"key": "pod", "value": "stub-pod-1"}},
				CurrentValue: "91.2%",
				DataSource:   "bk_monitor",
				Content:      "容器 CPU 使用率超过阈值",
				Detail:       map[string]any{"metric": "cpu_usage"},
				RelatedInfo:  map[string]any{"cluster": "stub-cluster"},
				BeginTime:    time.Now().Add(-1 * time.Hour).Unix(),
				EndTime:      time.Now().Unix(),
				LatestTime:   time.Now().Unix(),
				CreateTime:   time.Now().Add(-1 * time.Hour).Unix(),
			},
		},
		Total: 1,
	}, nil
}

// GetAlertDetail 模拟查询告警详情
func (s *StubClient) GetAlertDetail(ctx context.Context, req *AlertDetailReq) (map[string]any, error) {
	log.Infof(ctx, "Stub: GetAlertDetail request: bk_biz_id=%d, id=%s", req.BkBizID, req.ID)
	return map[string]any{
		"id":            req.ID,
		"event_id":      "stub-event-001",
		"alert_name":    "CPU 使用率过高",
		"strategy_name": "stub-cpu-usage-high",
		"status":        "ABNORMAL",
		"severity":      2,
		"content":       "容器 CPU 使用率超过阈值",
		"current_value": "91.2%",
		"target":        "stub-pod-1",
		"dimensions":    []map[string]any{{"key": "pod", "value": "stub-pod-1"}},
		"related_info":  map[string]any{"cluster": "stub-cluster"},
	}, nil
}

// GetDashboardDirectoryTree 获取蓝鲸监控仪表盘数据
func (s *StubClient) GetDashboardDirectoryTree(ctx context.Context, bkBizID int64) ([]*DashboardDirectoryNode, error) {
	log.Infof(ctx, "Stub: GetDashboardDirectoryTree request: bkBizID=%d", bkBizID)
	return []*DashboardDirectoryNode{
		{
			ID:    0,
			UID:   "",
			Title: "General",
			Dashboards: []DashboardItem{
				{
					ID:            1001,
					UID:           "test-dashboard-uid-1",
					Title:         "test dashboard",
					URI:           "db/test-dashboard",
					URL:           "/grafana/d/test-dashboard-uid-1/test-dashboard",
					Slug:          "test-dashboard",
					Tags:          []string{"test"},
					Editable:      true,
					HasPermission: true,
				},
			},
		},
		{
			ID:    2001,
			UID:   "test-folder-uid-1",
			Title: "test folder",
			URI:   "db/test-folder",
			URL:   "/grafana/dashboards/f/test-folder-uid-1/test-folder",
			Dashboards: []DashboardItem{
				{
					ID:            2002,
					UID:           "test-dashboard-uid-2",
					Title:         "example-dashboard",
					URI:           "db/example-dashboard",
					URL:           "/grafana/d/test-dashboard-uid-2/example-dashboard",
					Slug:          "example-dashboard",
					Tags:          []string{"example"},
					Editable:      true,
					HasPermission: true,
				},
			},
			HasFolderPermission: true,
		},
	}, nil
}

// GetDashboardDetail 模拟获取仪表盘详情，未知 uid 返回 (nil, nil)。
func (s *StubClient) GetDashboardDetail(
	ctx context.Context,
	bkBizID int64,
	dashboardUID string,
) (*DashboardDetail, error) {
	log.Infof(ctx, "Stub: GetDashboardDetail request: bkBizID=%d, uid=%s", bkBizID, dashboardUID)
	switch dashboardUID {
	case "test-dashboard-uid-1":
		return &DashboardDetail{ID: 1001, UID: dashboardUID, Title: "test dashboard", Slug: "test-dashboard"}, nil
	case "test-dashboard-uid-2":
		return &DashboardDetail{
			ID:    2002,
			UID:   dashboardUID,
			Title: "example-dashboard",
			Slug:  "example-dashboard",
		}, nil
	default:
		return nil, nil
	}
}
