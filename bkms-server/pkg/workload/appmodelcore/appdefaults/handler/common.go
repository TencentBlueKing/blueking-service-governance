// Package handler contains Gin handlers for workspace application defaults.
package handler

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appdefaults"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appdefaults/serializer"
)

// Handler handles workspace application-default APIs.
type Handler struct {
	registry *storereg.Registry
}

// New creates an application-default API handler.
func New(registry *storereg.Registry) *Handler {
	return &Handler{registry: registry}
}

func (h *Handler) rules() *appdefaults.RuleStore {
	return store.Of(h.registry.DB, appdefaults.RuleMeta)
}

type listRulesOutput[T any] struct {
	Data []T `json:"data"`
}

type ruleOutput[T any] struct {
	Data T `json:"data"`
}

func listRules[Output any](
	h *Handler,
	c *gin.Context,
	configType appdefaults.ConfigType,
	fromModel func(*Output, appdefaults.Rule) *Output,
) {
	var uri serializer.WorkspaceURIInput
	if err := ginutils.BindURI(c, &uri); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	workspace, err := perm.ValidateWorkspaceByID(ctx, h.registry, uri.WorkspaceID, perm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	rules, err := h.rules().List(ctx, appdefaults.ByConfigType(workspace.ID, configType))
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrapf(err, "list %s application default rules", configType), ruleRules)
		return
	}
	data := make([]*Output, 0, len(rules))
	for _, rule := range rules {
		data = append(data, fromModel(new(Output), rule))
	}
	ginutils.OK(c, listRulesOutput[*Output]{Data: data})
}

func createRule[Input, Output any](
	h *Handler,
	c *gin.Context,
	configType appdefaults.ConfigType,
	toModel func(Input) appdefaults.RuleDefinition,
	fromModel func(*Output, appdefaults.Rule) *Output,
) {
	input := new(Input)
	var uri serializer.WorkspaceURIInput
	if err := ginutils.BindURIJSON(c, &uri, input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	workspace, err := perm.ValidateWorkspaceByID(ctx, h.registry, uri.WorkspaceID, perm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	definition := toModel(*input)
	created := &appdefaults.Rule{
		WorkspaceID: workspace.ID,
		ConfigType:  configType,
		EnvTypes:    definition.EnvTypes,
		Spec:        definition.Spec,
	}
	if err = appdefaults.ValidateRule(created); err != nil {
		bkerrs.AbortWithErr(c, errors.Wrapf(err, "create %s application default rule", configType), ruleRules)
		return
	}
	if err = h.rules().Create(ctx, created); err != nil {
		bkerrs.AbortWithErr(c, errors.Wrapf(err, "create %s application default rule", configType), ruleRules)
		return
	}
	recordAudit(ctx, workspace.ID, audit.OperationTypeCreate, nil, created)
	ginutils.OK(c, ruleOutput[*Output]{Data: fromModel(new(Output), *created)})
}

func updateRule[Input, Output any](
	h *Handler,
	c *gin.Context,
	configType appdefaults.ConfigType,
	toModel func(Input) appdefaults.RuleDefinition,
	fromModel func(*Output, appdefaults.Rule) *Output,
) {
	input := new(Input)
	var uri serializer.RuleURIInput
	if err := ginutils.BindURIJSON(c, &uri, input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	workspace, err := perm.ValidateWorkspaceByID(ctx, h.registry, uri.WorkspaceID, perm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ruleID, err := bson.ObjectIDFromHex(uri.RuleID)
	if err != nil {
		bkerrs.AbortWithErr(c, bkerrs.Wrap(
			err, bkerrs.ErrCodeInvalidArgument, i18n.Msg("invalid application default rule ID"),
		))
		return
	}

	// Workspace and config type stay fixed by the route; updating another
	// section with the same rule ID therefore resolves as not found.
	before, err := h.rules().Get(ctx, appdefaults.ByID(workspace.ID, configType, ruleID))
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrapf(err, "update %s application default rule", configType), ruleRules)
		return
	}
	definition := toModel(*input)
	updated := *before
	updated.EnvTypes = definition.EnvTypes
	updated.Spec = definition.Spec
	if err = appdefaults.ValidateRule(&updated); err != nil {
		bkerrs.AbortWithErr(c, errors.Wrapf(err, "update %s application default rule", configType), ruleRules)
		return
	}
	// Replace the complete document so removed configuration cannot survive as stale BSON.
	if err = h.rules().Replace(ctx, &updated, appdefaults.ByID(workspace.ID, configType, ruleID)); err != nil {
		bkerrs.AbortWithErr(c, errors.Wrapf(err, "update %s application default rule", configType), ruleRules)
		return
	}
	recordAudit(ctx, workspace.ID, audit.OperationTypeUpdate, before, &updated)
	ginutils.OK(c, ruleOutput[*Output]{Data: fromModel(new(Output), updated)})
}

func deleteRule(
	h *Handler,
	c *gin.Context,
	configType appdefaults.ConfigType,
) {
	var uri serializer.RuleURIInput
	if err := ginutils.BindURI(c, &uri); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	workspace, err := perm.ValidateWorkspaceByID(ctx, h.registry, uri.WorkspaceID, perm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ruleID, err := bson.ObjectIDFromHex(uri.RuleID)
	if err != nil {
		bkerrs.AbortWithErr(c, bkerrs.Wrap(
			err, bkerrs.ErrCodeInvalidArgument, i18n.Msg("invalid application default rule ID"),
		))
		return
	}

	deleted, err := h.rules().GetAndDelete(ctx, appdefaults.ByID(workspace.ID, configType, ruleID))
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrapf(err, "delete %s application default rule", configType), ruleRules)
		return
	}
	recordAudit(ctx, workspace.ID, audit.OperationTypeDelete, deleted, nil)
	ginutils.OK(c, serializer.EmptyOutput{})
}

// ruleRules 把应用默认规则的业务错误映射为接口错误，其他错误由错误出口处理。
var ruleRules = bkerrs.Rules(
	bkerrs.WhenIs(appdefaults.ErrRuleNotFound, bkerrs.ErrCodeNotFound,
		i18n.Msg("application default rule not found")),
	bkerrs.WhenIs(appdefaults.ErrInvalidRule, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("invalid application default rule")),
	bkerrs.WhenIs(appdefaults.ErrRuleConflict, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("application default rule already exists for this environment type")),
)

func recordAudit(
	ctx context.Context,
	workspaceID string,
	operation audit.OperationType,
	before, after *appdefaults.Rule,
) {
	options := []audit.Option{
		audit.WithAttribute(audit.AttributeWorkspaceAppSpecDefaults),
		audit.WithWorkspaceID(workspaceID),
	}
	// Create and delete have only one side of the audit snapshot; update has
	// both.
	if before != nil {
		options = append(options, audit.WithDataBefore(before))
	}
	if after != nil {
		options = append(options, audit.WithDataAfter(after))
	}
	go audit.AddOperationRecordAsync(
		context.WithoutCancel(ctx),
		operation,
		audit.ResourceTypeWorkspace,
		workspaceID,
		options...,
	)
}
