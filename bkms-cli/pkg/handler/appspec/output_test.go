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
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/apptype"
)

var _ = Describe("Output Formatting", func() {
	Describe("FormatSectionTable", func() {
		It("should format resources table correctly", func() {
			replicas := int32(2)
			cpuReq := "0.5"
			cpuLim := "2"
			memReq := "256Mi"
			memLim := "2Gi"
			data := &client.ResourcesConfig{
				Replicas:       &replicas,
				CPURequests:    &cpuReq,
				CPULimits:      &cpuLim,
				MemoryRequests: &memReq,
				MemoryLimits:   &memLim,
			}
			result := FormatSectionTable(client.AppSpecSectionResources, data)
			Expect(result).To(ContainSubstring("Replicas:"))
			Expect(result).To(ContainSubstring("2"))
			Expect(result).To(ContainSubstring("CPU Requests:"))
		})

		It("should show Not configured for nil data", func() {
			result := FormatSectionTable(client.AppSpecSectionResources, (*client.ResourcesConfig)(nil))
			Expect(result).To(ContainSubstring("Not configured"))
		})

		It("should format underlay-ip table correctly", func() {
			enabled := true
			result := FormatSectionTable(
				client.AppSpecSectionTkeRouteEni,
				&client.TkeRouteEniConfig{Enabled: &enabled},
			)
			Expect(result).To(ContainSubstring("Enabled:"))
			Expect(result).To(ContainSubstring("true"))
		})

		It("should show a dash for unconfigured underlay-ip", func() {
			result := FormatSectionTable(
				client.AppSpecSectionTkeRouteEni,
				&client.TkeRouteEniConfig{Enabled: nil},
			)
			Expect(result).To(ContainSubstring("Enabled:"))
			Expect(result).To(ContainSubstring("-"))
		})

		It("should show Not configured for nil underlay-ip", func() {
			result := FormatSectionTable(client.AppSpecSectionTkeRouteEni, (*client.TkeRouteEniConfig)(nil))
			Expect(result).To(ContainSubstring("Not configured"))
		})

		It("should format dev-mode table correctly", func() {
			result := FormatSectionTable(client.AppSpecSectionDevMode, &client.DevModeConfig{
				Enabled:   true,
				WorkPath:  "/usr/local/trpc",
				MountPath: "/usr/local/trpc/dev-mode",
			})
			Expect(result).To(ContainSubstring("Enabled:"))
			Expect(result).To(ContainSubstring("true"))
			Expect(result).To(ContainSubstring("Work Path:"))
			Expect(result).To(ContainSubstring("/usr/local/trpc"))
			Expect(result).To(ContainSubstring("Mount Path:"))
		})

		It("should show Not configured for nil dev-mode", func() {
			result := FormatSectionTable(client.AppSpecSectionDevMode, (*client.DevModeConfig)(nil))
			Expect(result).To(ContainSubstring("Not configured"))
		})

		It("should format nested lifecycle handlers", func() {
			sleep, grace := "10", "45"
			result := FormatSectionTable(client.AppSpecSectionLifecycle, &client.LifecycleConfig{
				PostStart: &client.LifecycleHandlerConfig{
					Type: "HTTP",
					HTTP: &client.LifecycleHTTPGetActionConfig{URL: "http://127.0.0.1/warmup"},
				},
				PreStop: &client.LifecycleHandlerConfig{
					Type: "EXEC",
					Exec: &client.LifecycleExecActionConfig{
						ShCommand:    "echo draining",
						SleepSeconds: &sleep,
					},
				},
				TerminationGracePeriodSeconds: &grace,
			})
			Expect(result).To(MatchRegexp(`Grace Period \(s\):\s+45`))
			Expect(result).To(MatchRegexp(`URL:\s+http://127.0.0.1/warmup`))
			Expect(result).To(MatchRegexp(`Sleep Seconds:\s+10`))
			Expect(result).To(MatchRegexp(`Shell Command:\s+echo draining`))
			Expect(result).NotTo(ContainSubstring("Not configured"))
		})

		It("should show probe handler type and fields", func() {
			result := FormatSectionTable(client.AppSpecSectionProbe, &client.ProbeConfig{
				Readiness: &client.ProbeItemConfig{
					Handler: &client.ProbeHandlerConfig{Type: "HTTP", URL: "/healthz", Port: 18090},
				},
			})
			Expect(result).To(MatchRegexp(`Type:\s+HTTP`))
			Expect(result).To(MatchRegexp(`URL:\s+/healthz`))
			Expect(result).To(MatchRegexp(`Port:\s+18090`))
		})

		It("should still show probe fields when type is unexpected", func() {
			result := FormatSectionTable(client.AppSpecSectionProbe, &client.ProbeConfig{
				Liveness: &client.ProbeItemConfig{
					Handler: &client.ProbeHandlerConfig{URL: "/healthz", Port: 8080},
				},
			})
			Expect(result).To(MatchRegexp(`Type:\s+-`))
			Expect(result).To(MatchRegexp(`URL:\s+/healthz`))
			Expect(result).To(MatchRegexp(`Port:\s+8080`))
		})
	})

	Describe("FormatViewAllTable", func() {
		It("should output sections in correct order", func() {
			replicas := int32(2)
			result := &ViewAllResult{
				StartCommand: &StartCommandOutput{Command: []string{"./app"}, Args: []string{"--port", "8080"}},
				Resources:    &client.ResourcesConfig{Replicas: &replicas},
			}
			output := FormatViewAllTable(result)

			// Verify order: Start Command before Lifecycle before Probes before Resources
			Expect(output).To(ContainSubstring("=== Start Command ==="))
			Expect(output).To(ContainSubstring("=== Lifecycle ==="))
			Expect(output).To(ContainSubstring("=== Probes ==="))
			Expect(output).To(ContainSubstring("=== Resources ==="))
			Expect(output).To(ContainSubstring("=== Update Strategy ==="))
			Expect(output).To(ContainSubstring("=== Labels ==="))
			Expect(output).To(ContainSubstring("=== Annotations ==="))

			// Verify Start Command appears before Resources
			startCmdPos := indexOf(output, "=== Start Command ===")
			resourcesPos := indexOf(output, "=== Resources ===")
			Expect(startCmdPos).To(BeNumerically("<", resourcesPos))
		})

		It("should show Not configured for empty sections", func() {
			result := &ViewAllResult{}
			output := FormatViewAllTable(result)
			Expect(output).To(ContainSubstring("Not configured"))
		})

		It("should omit the Dev Mode section when it has no data", func() {
			enabled := true
			result := &ViewAllResult{
				UnderlayIP: &client.TkeRouteEniConfig{Enabled: &enabled},
			}
			output := FormatViewAllTable(result)

			Expect(output).To(ContainSubstring("=== Underlay IP ==="))
			Expect(output).NotTo(ContainSubstring("=== Dev Mode ==="))

			// Underlay IP 位于 Update Strategy 之后、Labels 之前
			Expect(indexOf(output, "=== Update Strategy ===")).To(
				BeNumerically("<", indexOf(output, "=== Underlay IP ===")))
			Expect(indexOf(output, "=== Underlay IP ===")).To(
				BeNumerically("<", indexOf(output, "=== Labels ===")))
		})

		It("should include the Dev Mode section when it has data", func() {
			enabled := true
			result := &ViewAllResult{
				UnderlayIP: &client.TkeRouteEniConfig{Enabled: &enabled},
				DevMode:    &client.DevModeConfig{Enabled: true, WorkPath: "/usr/local/trpc"},
			}
			output := FormatViewAllTable(result)

			Expect(output).To(ContainSubstring("=== Dev Mode ==="))
			Expect(indexOf(output, "=== Underlay IP ===")).To(
				BeNumerically("<", indexOf(output, "=== Dev Mode ===")))
			Expect(indexOf(output, "=== Dev Mode ===")).To(
				BeNumerically("<", indexOf(output, "=== Labels ===")))
		})
	})

	Describe("StartCommandOutput.FormatTable", func() {
		It("should format command and args", func() {
			o := &StartCommandOutput{
				Command: []string{"./server"},
				Args:    []string{"--config", "/etc/app.yaml"},
			}
			result := o.FormatTable()
			Expect(result).To(ContainSubstring("Command:"))
			Expect(result).To(ContainSubstring("./server"))
			Expect(result).To(ContainSubstring("Args:"))
			Expect(result).To(ContainSubstring("--config /etc/app.yaml"))
		})

		It("should format shell command instead of command and args", func() {
			o := &StartCommandOutput{ShCommand: "cd /app && ./server"}
			result := o.FormatTable()
			Expect(result).To(ContainSubstring("Shell Command:"))
			Expect(result).To(ContainSubstring("cd /app && ./server"))
			Expect(result).NotTo(ContainSubstring("Args:"))
		})

		It("should show Not configured when empty", func() {
			o := &StartCommandOutput{}
			result := o.FormatTable()
			Expect(result).To(ContainSubstring("Not configured"))
		})
	})

	Describe("client.IsAppModelType", func() {
		It("should return true for trpc, taf and bkmsApp", func() {
			Expect(apptype.IsAppModel("trpc")).To(BeTrue())
			Expect(apptype.IsAppModel("taf")).To(BeTrue())
			Expect(apptype.IsAppModel("bkmsApp")).To(BeTrue())
		})

		It("should return false for helm and agones", func() {
			Expect(apptype.IsAppModel("helm")).To(BeFalse())
			Expect(apptype.IsAppModel("agones")).To(BeFalse())
		})
	})
})

// indexOf returns the position of substr in s, or -1 if not found.
func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}
