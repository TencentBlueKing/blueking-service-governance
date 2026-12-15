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

package appspec

import (
	"fmt"
	"strings"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
)

// StartCommandOutput is the output structure for start command view.
type StartCommandOutput struct {
	Command   []string         `json:"command" yaml:"command"`
	Args      []string         `json:"args" yaml:"args"`
	ShCommand string           `json:"shCommand,omitempty" yaml:"shCommand,omitempty"`
	TrpcSpec  *client.TrpcSpec `json:"trpcSpec,omitempty" yaml:"trpcSpec,omitempty"`
	TafSpec   *client.TafSpec  `json:"tafSpec,omitempty" yaml:"tafSpec,omitempty"`
}

// FormatTable returns a plain-text table representation of the start command.
func (o *StartCommandOutput) FormatTable() string {
	if o == nil || (len(o.Command) == 0 && len(o.Args) == 0 && o.ShCommand == "") {
		return "  Not configured"
	}
	var sb strings.Builder
	if o.ShCommand != "" {
		fmt.Fprintf(&sb, "  %-20s %s", "Shell Command:", o.ShCommand)
	} else {
		fmt.Fprintf(&sb, "  %-20s %s\n", "Command:", formatStringSlice(o.Command))
		fmt.Fprintf(&sb, "  %-20s %s", "Args:", formatStringSlice(o.Args))
	}
	if o.TrpcSpec != nil {
		fmt.Fprintf(&sb, "\n  %-20s %s / %s / %s",
			"TrpcSpec:", o.TrpcSpec.Language, o.TrpcSpec.FilePath+"/"+o.TrpcSpec.FileName, "")
	}
	if o.TafSpec != nil {
		fmt.Fprintf(&sb, "\n  %-20s %s / %s",
			"TafSpec:", o.TafSpec.FilePath+"/"+o.TafSpec.FileName, "")
	}
	return sb.String()
}

// FormatViewAllTable formats the ViewAllResult as a plain-text table string.
func FormatViewAllTable(result *ViewAllResult) string {
	var sb strings.Builder

	// 1. Start Command
	sb.WriteString("=== Start Command ===\n")
	if result.StartCommand != nil {
		sb.WriteString(result.StartCommand.FormatTable())
	} else {
		sb.WriteString("  Not configured")
	}
	sb.WriteString("\n\n")

	// 2. Lifecycle
	sb.WriteString("=== Lifecycle ===\n")
	sb.WriteString(FormatLifecycleTable(result.Lifecycle))
	sb.WriteString("\n\n")

	// 3. Probes
	sb.WriteString("=== Probes ===\n")
	sb.WriteString(FormatProbeTable(result.Probe))
	sb.WriteString("\n\n")

	// 4. Resources
	sb.WriteString("=== Resources ===\n")
	sb.WriteString(FormatResourcesTable(result.Resources))
	sb.WriteString("\n\n")

	// 5. Update Strategy
	sb.WriteString("=== Update Strategy ===\n")
	sb.WriteString(FormatUpdateStrategyTable(result.UpdateStrategy))
	sb.WriteString("\n\n")

	// 6. Underlay IP
	sb.WriteString("=== Underlay IP ===\n")
	sb.WriteString(FormatUnderlayIPTable(result.UnderlayIP))
	sb.WriteString("\n\n")

	// 7. Dev Mode（仅环境级配置，查看默认配置时不展示）
	if result.DevMode != nil {
		sb.WriteString("=== Dev Mode ===\n")
		sb.WriteString(FormatDevModeTable(result.DevMode))
		sb.WriteString("\n\n")
	}

	// 8. Metadata - Labels
	sb.WriteString("=== Labels ===\n")
	sb.WriteString(FormatLabelsTable(result.Labels))
	sb.WriteString("\n\n")

	// 9. Metadata - Annotations
	sb.WriteString("=== Annotations ===\n")
	sb.WriteString(FormatAnnotationsTable(result.Annotations))

	return sb.String()
}

// FormatSectionTable formats a single section's data as a plain-text table string.
func FormatSectionTable(section client.AppSpecSectionName, data any) string {
	switch section {
	case client.AppSpecSectionResources:
		if v, ok := data.(*client.ResourcesConfig); ok {
			return FormatResourcesTable(v)
		}
	case client.AppSpecSectionUpdateStrategy:
		if v, ok := data.(*client.UpdateStrategyConfig); ok {
			return FormatUpdateStrategyTable(v)
		}
	case client.AppSpecSectionLifecycle:
		if v, ok := data.(*client.LifecycleConfig); ok {
			return FormatLifecycleTable(v)
		}
	case client.AppSpecSectionProbe:
		if v, ok := data.(*client.ProbeConfig); ok {
			return FormatProbeTable(v)
		}
	case client.AppSpecSectionLabels:
		if v, ok := data.(*client.LabelsConfig); ok {
			return FormatLabelsTable(v)
		}
	case client.AppSpecSectionAnnotations:
		if v, ok := data.(*client.AnnotationsConfig); ok {
			return FormatAnnotationsTable(v)
		}
	case client.AppSpecSectionTkeRouteEni:
		if v, ok := data.(*client.TkeRouteEniConfig); ok {
			return FormatUnderlayIPTable(v)
		}
	case client.AppSpecSectionDevMode:
		if v, ok := data.(*client.DevModeConfig); ok {
			return FormatDevModeTable(v)
		}
	}
	return "  Not configured"
}

// --- Section-specific table formatters ---

// FormatResourcesTable formats resources config as a table.
func FormatResourcesTable(r *client.ResourcesConfig) string {
	if r == nil {
		return "  Not configured"
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("  %-20s %s\n", "Replicas:", ptrInt32Str(r.Replicas)))
	sb.WriteString(fmt.Sprintf("  %-20s %s\n", "CPU Requests:", ptrStr(r.CPURequests)))
	sb.WriteString(fmt.Sprintf("  %-20s %s\n", "CPU Limits:", ptrStr(r.CPULimits)))
	sb.WriteString(fmt.Sprintf("  %-20s %s\n", "Memory Requests:", ptrStr(r.MemoryRequests)))
	sb.WriteString(fmt.Sprintf("  %-20s %s", "Memory Limits:", ptrStr(r.MemoryLimits)))
	return sb.String()
}

// FormatUpdateStrategyTable formats update-strategy config as a table.
func FormatUpdateStrategyTable(s *client.UpdateStrategyConfig) string {
	if s == nil {
		return "  Not configured"
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("  %-20s %s\n", "Max Surge:", ptrStr(s.MaxSurge)))
	sb.WriteString(fmt.Sprintf("  %-20s %s", "Max Unavailable:", ptrStr(s.MaxUnavailable)))
	return sb.String()
}

// FormatLifecycleTable formats lifecycle config as a table.
func FormatLifecycleTable(l *client.LifecycleConfig) string {
	if l == nil {
		return "  Not configured"
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("  %-20s %s\n", "Grace Period (s):", ptrStr(l.TerminationGracePeriodSeconds)))
	sb.WriteString("\n  [PostStart Hook]\n")
	sb.WriteString(formatLifecycleHandlerTable(l.PostStart))
	sb.WriteString("\n  [PreStop Hook]\n")
	sb.WriteString(formatLifecycleHandlerTable(l.PreStop))
	return sb.String()
}

func formatLifecycleHandlerTable(handler *client.LifecycleHandlerConfig) string {
	if handler == nil {
		return "    Not configured"
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("    %-18s %s\n", "Type:", orDash(handler.Type)))
	if e := handler.Exec; e != nil {
		if e.SleepSeconds != nil && *e.SleepSeconds != "" {
			sb.WriteString(fmt.Sprintf("    %-18s %s\n", "Sleep Seconds:", *e.SleepSeconds))
		}
		if e.ShCommand != "" {
			sb.WriteString(fmt.Sprintf("    %-18s %s\n", "Shell Command:", e.ShCommand))
		}
		if len(e.Command) > 0 {
			sb.WriteString(fmt.Sprintf("    %-18s %s\n", "Command:", strings.Join(e.Command, " ")))
		}
	}
	if h := handler.HTTP; h != nil {
		sb.WriteString(fmt.Sprintf("    %-18s %s\n", "URL:", h.URL))
		if len(h.Headers) > 0 {
			sb.WriteString(fmt.Sprintf("    %-18s %s\n", "Headers:", formatMap(h.Headers)))
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// FormatProbeTable formats probe config as a table.
func FormatProbeTable(p *client.ProbeConfig) string {
	if p == nil {
		return "  Not configured"
	}
	var sb strings.Builder
	sb.WriteString("\n  [Liveness Probe]\n")
	sb.WriteString(formatProbeItemTable(p.Liveness))
	sb.WriteString("\n  [Readiness Probe]\n")
	sb.WriteString(formatProbeItemTable(p.Readiness))
	sb.WriteString("\n  [Startup Probe]\n")
	sb.WriteString(formatProbeItemTable(p.Startup))
	return sb.String()
}

func formatProbeItemTable(item *client.ProbeItemConfig) string {
	if item == nil {
		return "    Not configured"
	}
	var sb strings.Builder
	// 按字段是否有值展示，而不是按 Type 分支：即使 Type 异常也不会隐藏已配置的数据
	if h := item.Handler; h != nil {
		sb.WriteString(fmt.Sprintf("    %-20s %s\n", "Type:", orDash(h.Type)))
		if h.URL != "" {
			sb.WriteString(fmt.Sprintf("    %-20s %s\n", "URL:", h.URL))
		}
		if h.Port > 0 {
			sb.WriteString(fmt.Sprintf("    %-20s %d\n", "Port:", h.Port))
		}
		if len(h.Headers) > 0 {
			sb.WriteString(fmt.Sprintf("    %-20s %s\n", "Headers:", formatMap(h.Headers)))
		}
		if h.ShCommand != "" {
			sb.WriteString(fmt.Sprintf("    %-20s %s\n", "Shell Command:", h.ShCommand))
		}
		if len(h.Command) > 0 {
			sb.WriteString(fmt.Sprintf("    %-20s %s\n", "Command:", strings.Join(h.Command, " ")))
		}
	}
	sb.WriteString(fmt.Sprintf("    %-20s %s\n", "Initial Delay (s):", ptrInt32Str(item.InitialDelaySeconds)))
	sb.WriteString(fmt.Sprintf("    %-20s %s\n", "Timeout (s):", ptrInt32Str(item.TimeoutSeconds)))
	sb.WriteString(fmt.Sprintf("    %-20s %s\n", "Period (s):", ptrInt32Str(item.PeriodSeconds)))
	sb.WriteString(fmt.Sprintf("    %-20s %s\n", "Success Threshold:", ptrInt32Str(item.SuccessThreshold)))
	sb.WriteString(fmt.Sprintf("    %-20s %s", "Failure Threshold:", ptrInt32Str(item.FailureThreshold)))
	return sb.String()
}

// FormatLabelsTable formats labels config as a table.
func FormatLabelsTable(l *client.LabelsConfig) string {
	if l == nil || len(l.Labels) == 0 {
		return "  Not configured"
	}
	var sb strings.Builder
	for k, v := range l.Labels {
		sb.WriteString(fmt.Sprintf("  %-30s %s\n", k+":", v))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// FormatAnnotationsTable formats annotations config as a table.
func FormatAnnotationsTable(a *client.AnnotationsConfig) string {
	if a == nil || len(a.Annotations) == 0 {
		return "  Not configured"
	}
	var sb strings.Builder
	for k, v := range a.Annotations {
		sb.WriteString(fmt.Sprintf("  %-30s %s\n", k+":", v))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// FormatUnderlayIPTable formats underlay-ip (tkeRouteEni) config as a table.
func FormatUnderlayIPTable(t *client.TkeRouteEniConfig) string {
	if t == nil {
		return "  Not configured"
	}
	return fmt.Sprintf("  %-20s %s", "Enabled:", ptrBoolStr(t.Enabled))
}

// FormatDevModeTable formats dev-mode config as a table.
// WorkPath/MountPath 由服务端按应用类型推导，此处仅作只读展示。
func FormatDevModeTable(d *client.DevModeConfig) string {
	if d == nil {
		return "  Not configured"
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("  %-20s %t\n", "Enabled:", d.Enabled))
	sb.WriteString(fmt.Sprintf("  %-20s %s\n", "Work Path:", orDash(d.WorkPath)))
	sb.WriteString(fmt.Sprintf("  %-20s %s", "Mount Path:", orDash(d.MountPath)))
	return sb.String()
}

// --- Helper functions ---

func ptrStr(p *string) string {
	if p == nil {
		return "-"
	}
	return *p
}

func ptrInt32Str(p *int32) string {
	if p == nil {
		return "-"
	}
	return fmt.Sprintf("%d", *p)
}

func ptrBoolStr(p *bool) string {
	if p == nil {
		return "-"
	}
	return fmt.Sprintf("%t", *p)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func formatStringSlice(s []string) string {
	if len(s) == 0 {
		return "-"
	}
	return strings.Join(s, " ")
}

func formatMap(m map[string]string) string {
	if len(m) == 0 {
		return "-"
	}
	pairs := make([]string, 0, len(m))
	for k, v := range m {
		pairs = append(pairs, fmt.Sprintf("%s=%s", k, v))
	}
	return strings.Join(pairs, ", ")
}
