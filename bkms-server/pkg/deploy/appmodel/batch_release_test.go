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

package appmodel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	tkex "github.com/Tencent/bk-bcs/bcs-scenarios/kourse/pkg/apis/tkex/v1alpha1"
	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/rest"

	build "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/batchrelease"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/releasestrategy"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/secret"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/cluster"
	k8skind "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/kind"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

const (
	fakeRolloutsPath    = "/apis/tkex.tencent.com/v1alpha1/namespaces/demo-ns/rollouts"
	fakeGameDeploysPath = "/apis/tkex.tencent.com/v1alpha1/namespaces/demo-ns/gamedeployments"
	fakePodsPath        = "/api/v1/namespaces/demo-ns/pods"
)

// fakeCluster 模拟 apiserver 中 Rollout、GameDeployment 与 Pod 资源：
//   - 未安装 Rollout CRD 时 rollouts 路径返回纯文本 404
//   - Rollout 的 SSA 仅在 spec 变化时递增 generation，并保留已有 status
//   - reconcile 为 true 时模拟控制器在 Rollout 下发后写入 workloadRevision 与 rolloutRevision；
//     observeSpecAfterGets 大于 0 时，rolloutRevision 在之后第 observeSpecAfterGets 次 GET 该 Rollout 时才写入，
//     模拟控制器滞后观察到新 spec
//   - staleWebhook 为 true 时模拟 webhook 缓存未同步，JSON Patch 修改 Pod 模板时仍注入 partition = replicas
//   - status 子资源的 Merge Patch 带有 resourceVersion 且与对象当前值不同时返回 409，写入后递增 resourceVersion；
//     afterRolloutGet 在每次返回 Rollout 之后修改它，模拟读取与写入之间控制器或其他请求的修改
type fakeCluster struct {
	mu                   sync.Mutex
	rolloutInstalled     bool
	reconcile            bool
	observeSpecAfterGets int
	failRolloutDelete    bool
	staleWebhook         bool
	afterRolloutGet      func(rollout map[string]any)
	rollouts             map[string]map[string]any
	gameDeploys          map[string]map[string]any
	pods                 map[string]map[string]any
	requests             []string

	pendingRolloutRevision string
	pendingGets            int
}

func newFakeCluster() *fakeCluster {
	return &fakeCluster{
		rolloutInstalled: true,
		reconcile:        true,
		rollouts:         map[string]map[string]any{},
		gameDeploys:      map[string]map[string]any{},
		pods:             map[string]map[string]any{},
	}
}

func (s *fakeCluster) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	contentType := r.Header.Get("Content-Type")
	s.requests = append(s.requests, r.Method+" "+r.URL.Path+" "+contentType)
	data, _ := io.ReadAll(r.Body)

	var store map[string]map[string]any
	var prefix string
	switch {
	case strings.HasPrefix(r.URL.Path, fakeRolloutsPath) && s.rolloutInstalled:
		store, prefix = s.rollouts, fakeRolloutsPath
	case strings.HasPrefix(r.URL.Path, fakeGameDeploysPath):
		store, prefix = s.gameDeploys, fakeGameDeploysPath
	case strings.HasPrefix(r.URL.Path, fakePodsPath):
		store, prefix = s.pods, fakePodsPath
	default:
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("404 page not found"))
		return
	}

	name := strings.Trim(strings.TrimPrefix(r.URL.Path, prefix), "/")
	name, isStatus := strings.CutSuffix(name, "/status")
	if name == "" {
		items := make([]any, 0, len(store))
		for _, obj := range store {
			items = append(items, obj)
		}
		fakeWriteJSON(w, http.StatusOK, map[string]any{
			"apiVersion": "v1", "kind": "List", "metadata": map[string]any{}, "items": items,
		})
		return
	}

	obj, exists := store[name]
	switch {
	case r.Method == http.MethodPatch && contentType == "application/apply-patch+yaml":
		var body map[string]any
		Expect(json.Unmarshal(data, &body)).To(Succeed())
		if prefix == fakeRolloutsPath {
			s.applyRollout(name, body)
		} else {
			store[name] = body
		}
		fakeWriteJSON(w, http.StatusOK, store[name])
	case !exists:
		fakeWriteJSON(w, http.StatusNotFound, map[string]any{
			"kind": "Status", "apiVersion": "v1", "status": "Failure",
			"reason": "NotFound", "code": http.StatusNotFound,
		})
	case r.Method == http.MethodDelete && s.failRolloutDelete:
		fakeWriteJSON(w, http.StatusInternalServerError, map[string]any{
			"kind": "Status", "apiVersion": "v1", "status": "Failure",
			"message": "etcd unavailable", "reason": "InternalError", "code": http.StatusInternalServerError,
		})
	case r.Method == http.MethodDelete:
		delete(store, name)
		fakeWriteJSON(w, http.StatusOK, map[string]any{"kind": "Status", "apiVersion": "v1", "status": "Success"})
	case r.Method == http.MethodPatch && contentType == "application/merge-patch+json" && isStatus:
		var body map[string]any
		Expect(json.Unmarshal(data, &body)).To(Succeed())
		metadata := obj["metadata"].(map[string]any)
		if rv, _, _ := unstructured.NestedString(body, "metadata", "resourceVersion"); rv != "" &&
			rv != metadata["resourceVersion"] {
			fakeWriteJSON(w, http.StatusConflict, map[string]any{
				"kind": "Status", "apiVersion": "v1", "status": "Failure",
				"reason": "Conflict", "code": http.StatusConflict,
			})
			return
		}
		// status 子资源只接受对 status 的修改
		applyFakeMergePatch(obj, map[string]any{"status": body["status"]})
		bumpFakeResourceVersion(obj)
		fakeWriteJSON(w, http.StatusOK, obj)
	case r.Method == http.MethodPatch && contentType == "application/json-patch+json":
		var ops []map[string]any
		Expect(json.Unmarshal(data, &ops)).To(Succeed())
		applyFakeJSONPatch(obj, ops)
		if prefix == fakeGameDeploysPath && s.staleWebhook && strings.Contains(string(data), "/spec/template") {
			spec := obj["spec"].(map[string]any)
			spec["updateStrategy"].(map[string]any)["partition"] = spec["replicas"]
		}
		fakeWriteJSON(w, http.StatusOK, obj)
	default:
		if prefix == fakeRolloutsPath && s.pendingGets > 0 {
			s.pendingGets--
			if s.pendingGets == 0 {
				obj["status"].(map[string]any)["rolloutRevision"] = s.pendingRolloutRevision
			}
		}
		fakeWriteJSON(w, http.StatusOK, obj)
		if prefix == fakeRolloutsPath && s.afterRolloutGet != nil {
			s.afterRolloutGet(obj)
		}
	}
}

// bumpFakeResourceVersion 模拟 apiserver 在对象每次写入后更新 resourceVersion
func bumpFakeResourceVersion(obj map[string]any) {
	metadata := obj["metadata"].(map[string]any)
	rv, _ := strconv.Atoi(fmt.Sprint(metadata["resourceVersion"]))
	metadata["resourceVersion"] = strconv.Itoa(rv + 1)
}

func (s *fakeCluster) applyRollout(name string, body map[string]any) {
	generation := int64(1)
	status := map[string]any{}
	if prev, exists := s.rollouts[name]; exists {
		generation, _, _ = unstructured.NestedInt64(prev, "metadata", "generation")
		if !reflect.DeepEqual(prev["spec"], body["spec"]) {
			generation++
		}
		if prevStatus, ok := prev["status"].(map[string]any); ok {
			status = prevStatus
		}
	}
	body["metadata"].(map[string]any)["generation"] = generation
	body["status"] = status
	s.rollouts[name] = body

	if !s.reconcile {
		return
	}
	if status["workloadRevision"] == nil {
		status["workloadRevision"] = name + "-1"
	}
	revision := fmt.Sprintf("%s-rev-%d", name, generation)
	if s.observeSpecAfterGets == 0 {
		status["rolloutRevision"] = revision
		return
	}
	s.pendingRolloutRevision, s.pendingGets = revision, s.observeSpecAfterGets
}

func (s *fakeCluster) requestsWith(substr string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ret []string
	for _, req := range s.requests {
		if strings.Contains(req, substr) {
			ret = append(ret, req)
		}
	}
	return ret
}

// applyFakeJSONPatch 仅支持测试用到的 remove / replace，数组元素只支持 replace
func applyFakeJSONPatch(obj map[string]any, ops []map[string]any) {
	for _, op := range ops {
		fields := strings.Split(strings.TrimPrefix(op["path"].(string), "/"), "/")
		var parent any = obj
		for _, field := range fields[:len(fields)-1] {
			if list, ok := parent.([]any); ok {
				parent = list[fakeIndex(field)]
			} else {
				parent = parent.(map[string]any)[field]
			}
		}
		last := fields[len(fields)-1]
		switch p := parent.(type) {
		case []any:
			p[fakeIndex(last)] = op["value"]
		case map[string]any:
			if op["op"] == "remove" {
				delete(p, last)
			} else {
				p[last] = op["value"]
			}
		}
	}
}

// applyFakeMergePatch 按 JSON Merge Patch（RFC 7386）语义修改 obj：null 删除字段，对象逐层合并
func applyFakeMergePatch(obj, patch map[string]any) {
	for key, value := range patch {
		if value == nil {
			delete(obj, key)
			continue
		}
		patchChild, isObject := value.(map[string]any)
		objChild, objIsObject := obj[key].(map[string]any)
		if isObject && objIsObject {
			applyFakeMergePatch(objChild, patchChild)
			continue
		}
		if isObject {
			objChild = map[string]any{}
			applyFakeMergePatch(objChild, patchChild)
			value = objChild
		}
		obj[key] = value
	}
}

func fakeIndex(field string) int {
	idx, err := strconv.Atoi(field)
	Expect(err).NotTo(HaveOccurred())
	return idx
}

func fakeWriteJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	Expect(json.NewEncoder(w).Encode(body)).To(Succeed())
}

func fakeGameDeploy(labels map[string]any, replicas, partition int64) map[string]any {
	return map[string]any{
		"apiVersion": "tkex.tencent.com/v1alpha1",
		"kind":       "GameDeployment",
		"metadata":   map[string]any{"name": "demo", "namespace": "demo-ns", "labels": labels},
		"spec": map[string]any{
			"replicas":       replicas,
			"updateStrategy": map[string]any{"partition": partition},
		},
	}
}

var _ = Describe("deleteRollout", func() {
	var (
		ctx    context.Context
		fake   *fakeCluster
		server *httptest.Server
		cfg    *cluster.Config
		record *Record
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		fake = newFakeCluster()
		server = httptest.NewServer(fake)
		cfg = &cluster.Config{Rest: &rest.Config{Host: server.URL}, ClusterID: "BCS-K8S-00000"}
		record = &Record{
			Namespace:    "demo-ns",
			WorkloadKind: k8skind.GameDeploy,
			ResourceKeys: ResourceKeys{{Kind: k8skind.GameDeploy, Name: "demo"}, {Kind: "Service", Name: "demo"}},
		}
	})

	AfterEach(func() {
		server.Close()
	})

	It("deletes the rollout named after the main workload", func() {
		fake.rollouts["demo"] = map[string]any{
			"apiVersion": batchrelease.APIVersion, "kind": batchrelease.Kind,
			"metadata": map[string]any{"name": "demo"},
		}

		Expect(deleteRollout(ctx, cfg, record)).To(Succeed())
		Expect(fake.rollouts).NotTo(HaveKey("demo"))
	})

	It("succeeds when the rollout or the rollout CRD does not exist", func() {
		Expect(deleteRollout(ctx, cfg, record)).To(Succeed())

		fake.rolloutInstalled = false
		Expect(deleteRollout(ctx, cfg, record)).To(Succeed())
	})

	It("skips a Deployment main workload", func() {
		record.WorkloadKind = k8skind.Deploy
		record.ResourceKeys = ResourceKeys{{Kind: k8skind.Deploy, Name: "demo"}}

		Expect(deleteRollout(ctx, cfg, record)).To(Succeed())
		Expect(fake.requestsWith("/")).To(BeEmpty())
	})
})

var _ = Describe("workloadRollout", func() {
	var (
		ctx    context.Context
		fake   *fakeCluster
		server *httptest.Server
		cfg    *cluster.Config
		gd     *tkex.GameDeployment

		origTimeout, origInterval time.Duration
	)

	strategy := &releasestrategy.ReleaseStrategy{Batches: []releasestrategy.Batch{
		{Target: "1", PauseMode: releasestrategy.PauseModePermanent},
		{Target: "50%", PauseMode: releasestrategy.PauseModeNone},
	}}

	newRollout := func(kind string, strategy *releasestrategy.ReleaseStrategy) *workloadRollout {
		rollout, err := newWorkloadRollout(cfg, "demo-ns", kind, "demo", strategy)
		Expect(err).NotTo(HaveOccurred())
		return rollout
	}

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		fake = newFakeCluster()
		server = httptest.NewServer(fake)
		cfg = &cluster.Config{Rest: &rest.Config{Host: server.URL}, ClusterID: "BCS-K8S-00000"}
		gd = &tkex.GameDeployment{
			ObjectMeta: metav1.ObjectMeta{Name: "demo"},
			Spec: tkex.GameDeploymentSpec{
				Replicas:       lo.ToPtr(int32(4)),
				UpdateStrategy: tkex.GameDeploymentUpdateStrategy{Partition: lo.ToPtr(intstr.FromInt32(0))},
			},
		}

		origTimeout, origInterval = rolloutWaitTimeout, rolloutWaitInterval
		rolloutWaitTimeout, rolloutWaitInterval = 300*time.Millisecond, 10*time.Millisecond
	})

	AfterEach(func() {
		server.Close()
		rolloutWaitTimeout, rolloutWaitInterval = origTimeout, origInterval
	})

	It("rejects a Deployment main workload with a strategy without touching the cluster", func() {
		_, err := newWorkloadRollout(cfg, "demo-ns", k8skind.Deploy, "demo", strategy)
		Expect(errors.Is(err, batchrelease.ErrWorkloadNotSupported)).To(BeTrue())
		Expect(fake.requestsWith("/")).To(BeEmpty())
	})

	Context("when releasing in batches", func() {
		It("applies the rollout, labels the workload and verifies the injected partition", func() {
			fake.gameDeploys["demo"] = fakeGameDeploy(nil, 4, 0)

			rollout := newRollout(k8skind.GameDeploy, strategy)
			Expect(rollout.SetDeployID("deploy-1")).To(Succeed())
			Expect(rollout.BeforeWorkloadUpdate(ctx, gd)).To(Succeed())

			Expect(fake.rollouts["demo"]).To(HaveKeyWithValue("metadata", HaveKeyWithValue(
				"annotations", HaveKeyWithValue(AnnotationKeyDeployID, "deploy-1"),
			)))
			Expect(fake.rollouts["demo"]).To(HaveKeyWithValue("spec", And(
				HaveKeyWithValue("type", "Canary"),
				HaveKeyWithValue("failurePolicy", "Present"),
				HaveKeyWithValue("steps", Equal([]any{
					map[string]any{"replicas": float64(1), "pause": map[string]any{}},
					map[string]any{"replicas": "50%"},
				})),
			)))
			Expect(gd.Labels).To(HaveKeyWithValue("rollout", "true"))

			injected := &unstructured.Unstructured{Object: fakeGameDeploy(nil, 4, 4)}
			Expect(rollout.AfterWorkloadUpdate(ctx, injected)).To(Succeed())
			notInjected := &unstructured.Unstructured{Object: fakeGameDeploy(nil, 4, 0)}
			Expect(rollout.AfterWorkloadUpdate(ctx, notInjected)).To(
				MatchError(ContainSubstring("rollout webhook did not take effect")),
			)
		})

		It("skips waiting and verifying when the workload is created for the first time", func() {
			fake.reconcile = false

			rollout := newRollout(k8skind.GameDeploy, strategy)
			Expect(rollout.BeforeWorkloadUpdate(ctx, gd)).To(Succeed())
			Expect(fake.rollouts).To(HaveKey("demo"))
			Expect(gd.Labels).To(HaveKeyWithValue("rollout", "true"))
			Expect(
				rollout.AfterWorkloadUpdate(ctx, &unstructured.Unstructured{Object: fakeGameDeploy(nil, 4, 0)}),
			).To(Succeed())
		})

		It("fails when the controller does not reconcile the rollout in time", func() {
			fake.reconcile = false
			fake.gameDeploys["demo"] = fakeGameDeploy(nil, 4, 0)

			err := newRollout(k8skind.GameDeploy, strategy).BeforeWorkloadUpdate(ctx, gd)
			Expect(err).To(MatchError(ContainSubstring("wait rollout demo-ns/demo to be reconciled")))
		})

		Context("with a leftover rollout reconciled by a previous release", func() {
			BeforeEach(func() {
				fake.gameDeploys["demo"] = fakeGameDeploy(map[string]any{"rollout": "true"}, 4, 0)
				previous := &releasestrategy.ReleaseStrategy{Batches: []releasestrategy.Batch{
					{Target: "3", PauseMode: releasestrategy.PauseModePermanent},
				}}
				Expect(newRollout(k8skind.GameDeploy, previous).BeforeWorkloadUpdate(ctx, gd)).To(Succeed())
				Expect(fake.rollouts["demo"]["status"]).To(HaveKeyWithValue("rolloutRevision", "demo-rev-1"))
			})

			It("waits for the controller to observe the changed spec", func() {
				fake.observeSpecAfterGets = 3

				Expect(newRollout(k8skind.GameDeploy, strategy).BeforeWorkloadUpdate(ctx, gd)).To(Succeed())
				// workloadRevision 早已写入，只有等到 rolloutRevision 更新才能返回
				Expect(fake.pendingGets).To(BeZero())
				Expect(fake.rollouts["demo"]["status"]).To(HaveKeyWithValue("rolloutRevision", "demo-rev-2"))
			})

			It("fails when the controller does not observe the changed spec in time", func() {
				fake.observeSpecAfterGets = 1000

				err := newRollout(k8skind.GameDeploy, strategy).BeforeWorkloadUpdate(ctx, gd)
				Expect(err).To(MatchError(ContainSubstring("wait rollout demo-ns/demo to be reconciled")))
			})

			It("does not wait for the rollout revision when the spec is unchanged", func() {
				Expect(newRollout(k8skind.GameDeploy, strategy).BeforeWorkloadUpdate(ctx, gd)).To(Succeed())
				fake.observeSpecAfterGets = 1000

				Expect(newRollout(k8skind.GameDeploy, strategy).BeforeWorkloadUpdate(ctx, gd)).To(Succeed())
				Expect(fake.rollouts["demo"]["metadata"]).To(HaveKeyWithValue("generation", BeNumerically("==", 2)))
			})
		})

		It("passes the strategy check without a leftover rollout", func() {
			fake.gameDeploys["demo"] = fakeGameDeploy(nil, 4, 0)
			Expect(newRollout(k8skind.GameDeploy, strategy).CheckStrategy(ctx)).To(Succeed())

			fake.rolloutInstalled = false
			Expect(newRollout(k8skind.GameDeploy, strategy).CheckStrategy(ctx)).To(Succeed())
		})

		Context("with a leftover rollout having an unfinished release", func() {
			previous := &releasestrategy.ReleaseStrategy{Batches: []releasestrategy.Batch{
				{Target: "3", PauseMode: releasestrategy.PauseModePermanent},
			}}
			// specOf 返回按 s 生成的 Rollout spec，经过 JSON 编解码，与 apiserver 返回的对象一致
			specOf := func(s *releasestrategy.ReleaseStrategy) map[string]any {
				manifest, err := batchrelease.BuildManifest(k8skind.GameDeploy, "demo", s.Batches)
				Expect(err).NotTo(HaveOccurred())
				data, err := json.Marshal(manifest["spec"])
				Expect(err).NotTo(HaveOccurred())
				var spec map[string]any
				Expect(json.Unmarshal(data, &spec)).To(Succeed())
				return spec
			}
			// leftoverRollout 返回上一次发布遗留的 Rollout，stepStatus 为 nil 时为批次全部走完后的 {}
			leftoverRollout := func(phase string, stepStatus, spec map[string]any) map[string]any {
				return map[string]any{
					"apiVersion": batchrelease.APIVersion, "kind": batchrelease.Kind,
					"metadata": map[string]any{"name": "demo", "generation": int64(1)},
					"spec":     spec,
					"status": map[string]any{
						"phase":            phase,
						"workloadRevision": "demo-1",
						"rolloutRevision":  "demo-rev-1",
						"stepStatus":       lo.Ternary(stepStatus == nil, map[string]any{}, stepStatus),
					},
				}
			}
			unfinishedReleases := []TableEntry{
				Entry("paused in the middle of the release", batchrelease.RolloutPhaseRunning,
					map[string]any{"currentStepIndex": int64(1), "currentStepPhase": "PausedPermanently"}),
				Entry("updating the remaining instances", batchrelease.RolloutPhaseUpdatingPrimary, nil),
				Entry("cleaning the canary at the start or end of a release",
					batchrelease.RolloutPhaseCleaningCanary, nil),
				Entry("rolled back", batchrelease.RolloutPhaseRollbackCompleted,
					map[string]any{"currentStepIndex": int64(-1)}),
			}

			BeforeEach(func() {
				fake.gameDeploys["demo"] = fakeGameDeploy(map[string]any{"rollout": "true"}, 4, 0)
			})

			DescribeTable("keeps the rollout and lets the webhook take over the workload with the same steps",
				func(phase string, stepStatus map[string]any) {
					fake.rollouts["demo"] = leftoverRollout(phase, stepStatus, specOf(strategy))

					rollout := newRollout(k8skind.GameDeploy, strategy)
					Expect(rollout.SetDeployID("deploy-2")).To(Succeed())
					Expect(rollout.CheckStrategy(ctx)).To(Succeed())
					Expect(rollout.BeforeWorkloadUpdate(ctx, gd)).To(Succeed())

					Expect(fake.requestsWith(http.MethodDelete)).To(BeEmpty())
					Expect(fake.rollouts["demo"]).To(And(
						HaveKeyWithValue("metadata", And(
							HaveKeyWithValue("generation", BeNumerically("==", 1)),
							HaveKeyWithValue("annotations", HaveKeyWithValue(AnnotationKeyDeployID, "deploy-2")),
						)),
						HaveKeyWithValue("status", HaveKeyWithValue("phase", phase)),
					))
					Expect(gd.Labels).To(HaveKeyWithValue("rollout", "true"))
					Expect(gd.Spec.UpdateStrategy.Partition).To(Equal(lo.ToPtr(intstr.FromInt32(0))))

					injected := &unstructured.Unstructured{
						Object: fakeGameDeploy(map[string]any{"rollout": "true"}, 4, 4),
					}
					Expect(rollout.AfterWorkloadUpdate(ctx, injected)).To(Succeed())
				},
				unfinishedReleases,
			)

			DescribeTable("rejects different steps without touching the rollout or the workload",
				func(phase string, stepStatus map[string]any) {
					fake.rollouts["demo"] = leftoverRollout(phase, stepStatus, specOf(previous))

					rollout := newRollout(k8skind.GameDeploy, strategy)
					err := rollout.CheckStrategy(ctx)
					Expect(errors.Is(err, batchrelease.ErrStrategyChangeNotAllowed)).To(BeTrue())
					err = rollout.BeforeWorkloadUpdate(ctx, gd)
					Expect(errors.Is(err, batchrelease.ErrStrategyChangeNotAllowed)).To(BeTrue())

					Expect(fake.requestsWith("apply-patch")).To(BeEmpty())
					Expect(fake.requestsWith(http.MethodDelete)).To(BeEmpty())
					Expect(gd.Labels).NotTo(HaveKey("rollout"))
				},
				unfinishedReleases,
			)

			It("applies different steps when the leftover rollout is healthy", func() {
				fake.rollouts["demo"] = leftoverRollout(batchrelease.RolloutPhaseHealthy, nil, specOf(previous))

				rollout := newRollout(k8skind.GameDeploy, strategy)
				Expect(rollout.CheckStrategy(ctx)).To(Succeed())
				Expect(rollout.BeforeWorkloadUpdate(ctx, gd)).To(Succeed())
				Expect(fake.requestsWith(http.MethodDelete)).To(BeEmpty())
				Expect(fake.rollouts["demo"]).To(HaveKeyWithValue("spec", HaveKeyWithValue("steps", HaveLen(2))))
			})

			It("applies different steps when the workload does not exist", func() {
				delete(fake.gameDeploys, "demo")
				fake.rollouts["demo"] = leftoverRollout(
					batchrelease.RolloutPhaseRollbackCompleted, map[string]any{"currentStepIndex": int64(-1)},
					specOf(previous),
				)

				rollout := newRollout(k8skind.GameDeploy, strategy)
				Expect(rollout.CheckStrategy(ctx)).To(Succeed())
				Expect(rollout.BeforeWorkloadUpdate(ctx, gd)).To(Succeed())
				Expect(fake.rollouts["demo"]).To(HaveKeyWithValue("spec", HaveKeyWithValue("steps", HaveLen(2))))
			})
		})

		It("fails with the cluster reason when the rollout CRD is not installed", func() {
			fake.rolloutInstalled = false
			fake.gameDeploys["demo"] = fakeGameDeploy(nil, 4, 0)

			err := newRollout(k8skind.GameDeploy, strategy).BeforeWorkloadUpdate(ctx, gd)
			Expect(errors.Is(err, batchrelease.ErrRolloutNotInstalled)).To(BeTrue())
			Expect(err.Error()).To(ContainSubstring("the server could not find the requested resource"))
			Expect(gd.Labels).NotTo(HaveKey("rollout"))
		})

		It("appends the rollout to the snapshot objects without modifying the extra objects", func() {
			extraObjs := make([]unstructured.Unstructured, 1, 2)
			extraObjs[0] = unstructured.Unstructured{Object: map[string]any{"kind": "Service"}}

			objs := newRollout(k8skind.GameDeploy, strategy).SnapshotObjects(extraObjs)
			Expect(objs).To(HaveLen(2))
			Expect(objs[1].GetKind()).To(Equal(batchrelease.Kind))
			Expect(extraObjs[:2][1].Object).To(BeNil())
		})
	})

	Context("when updating all instances at once", func() {
		It("deletes the leftover rollout, removes the label and resets the partition", func() {
			fake.rollouts["demo"] = map[string]any{
				"apiVersion": batchrelease.APIVersion, "kind": batchrelease.Kind,
				"metadata": map[string]any{"name": "demo"},
			}
			fake.gameDeploys["demo"] = fakeGameDeploy(map[string]any{"rollout": "true", "app": "demo"}, 4, 0)

			rollout := newRollout(k8skind.GameDeploy, nil)
			Expect(rollout.BeforeWorkloadUpdate(ctx, gd)).To(Succeed())
			Expect(fake.rollouts).NotTo(HaveKey("demo"))
			labels := fake.gameDeploys["demo"]["metadata"].(map[string]any)["labels"]
			Expect(labels).To(Equal(map[string]any{"app": "demo"}))

			// webhook 缓存未同步时仍注入了 partition，更新后需放开
			fake.gameDeploys["demo"] = fakeGameDeploy(nil, 4, 4)
			Expect(
				rollout.AfterWorkloadUpdate(ctx, &unstructured.Unstructured{Object: fakeGameDeploy(nil, 4, 4)}),
			).To(Succeed())
			updateStrategy := fake.gameDeploys["demo"]["spec"].(map[string]any)["updateStrategy"]
			Expect(updateStrategy).To(HaveKeyWithValue("partition", BeNumerically("==", 0)))
		})

		It("does nothing when there is no leftover rollout, label or partition", func() {
			fake.gameDeploys["demo"] = fakeGameDeploy(map[string]any{"app": "demo"}, 4, 0)

			rollout := newRollout(k8skind.GameDeploy, nil)
			Expect(rollout.BeforeWorkloadUpdate(ctx, gd)).To(Succeed())
			Expect(
				rollout.AfterWorkloadUpdate(ctx, &unstructured.Unstructured{Object: fakeGameDeploy(nil, 4, 0)}),
			).To(Succeed())
			Expect(fake.requestsWith(http.MethodDelete)).To(BeEmpty())
			Expect(fake.requestsWith(http.MethodPatch)).To(BeEmpty())
		})

		It("resets the partition even if the rollout was deleted by a previous attempt", func() {
			fake.gameDeploys["demo"] = fakeGameDeploy(map[string]any{"app": "demo"}, 4, 4)

			rollout := newRollout(k8skind.GameDeploy, nil)
			Expect(rollout.BeforeWorkloadUpdate(ctx, gd)).To(Succeed())
			Expect(
				rollout.AfterWorkloadUpdate(ctx, &unstructured.Unstructured{Object: fakeGameDeploy(nil, 4, 4)}),
			).To(Succeed())
			Expect(fake.requestsWith(http.MethodDelete)).To(BeEmpty())
			updateStrategy := fake.gameDeploys["demo"]["spec"].(map[string]any)["updateStrategy"]
			Expect(updateStrategy).To(HaveKeyWithValue("partition", BeNumerically("==", 0)))
		})

		It("treats a cluster without the rollout CRD as having nothing to clean up", func() {
			fake.rolloutInstalled = false

			Expect(newRollout(k8skind.GameDeploy, nil).BeforeWorkloadUpdate(ctx, gd)).To(Succeed())
			Expect(fake.requestsWith(http.MethodDelete)).To(BeEmpty())
		})

		It("fails without touching the workload when deleting the rollout fails", func() {
			fake.failRolloutDelete = true
			fake.rollouts["demo"] = map[string]any{
				"apiVersion": batchrelease.APIVersion, "kind": batchrelease.Kind,
				"metadata": map[string]any{"name": "demo"},
			}
			fake.gameDeploys["demo"] = fakeGameDeploy(map[string]any{"rollout": "true"}, 4, 0)

			err := newRollout(k8skind.GameDeploy, nil).BeforeWorkloadUpdate(ctx, gd)
			Expect(err).To(MatchError(ContainSubstring("etcd unavailable")))
			Expect(fake.requestsWith(fakeGameDeploysPath)).To(BeEmpty())
		})

		It("skips the strategy check", func() {
			fake.rollouts["demo"] = map[string]any{
				"apiVersion": batchrelease.APIVersion, "kind": batchrelease.Kind,
				"metadata": map[string]any{"name": "demo"},
				"status":   map[string]any{"phase": batchrelease.RolloutPhaseRunning},
			}

			Expect(newRollout(k8skind.GameDeploy, nil).CheckStrategy(ctx)).To(Succeed())
			Expect(fake.requestsWith("/")).To(BeEmpty())
		})

		It("keeps the extra objects as the snapshot objects", func() {
			extraObjs := []unstructured.Unstructured{{Object: map[string]any{"kind": "Service"}}}
			Expect(newRollout(k8skind.GameDeploy, nil).SnapshotObjects(extraObjs)).To(Equal(extraObjs))
		})
	})

	It("does nothing for a Deployment main workload", func() {
		rollout := newRollout(k8skind.Deploy, nil)
		Expect(rollout.BeforeWorkloadUpdate(ctx, gd)).To(Succeed())
		Expect(rollout.AfterWorkloadUpdate(ctx, nil)).To(Succeed())
		Expect(fake.requestsWith("/")).To(BeEmpty())
	})
})

var _ = Describe("UpdateInstances with a leftover rollout", func() {
	const repo = "registry.example.com:5000/team/image"
	var (
		ctx      context.Context
		fake     *fakeCluster
		server   *httptest.Server
		mocker   *mockey.Mocker
		deployer *Deployer
	)

	leftoverRollout := func() map[string]any {
		return map[string]any{
			"apiVersion": batchrelease.APIVersion, "kind": batchrelease.Kind,
			"metadata": map[string]any{"name": "demo"},
		}
	}
	// gameDeployWithImage 返回包含主容器镜像的 GameDeployment
	gameDeployWithImage := func(labels map[string]any) map[string]any {
		obj := fakeGameDeploy(labels, 4, 0)
		obj["spec"].(map[string]any)["template"] = map[string]any{"spec": map[string]any{
			"containers": []any{map[string]any{"name": "main", "image": repo + ":v1"}},
		}}
		return obj
	}
	gameDeploySpec := func() map[string]any {
		return fake.gameDeploys["demo"]["spec"].(map[string]any)
	}
	mainImage := func() any {
		containers := gameDeploySpec()["template"].(map[string]any)["spec"].(map[string]any)["containers"]
		return containers.([]any)[0].(map[string]any)["image"]
	}

	BeforeEach(func() {
		ctx = auth.WithUser(testutil.NewDefaultTenantContext(), auth.NewUserByID("tester"))
		fake = newFakeCluster()
		server = httptest.NewServer(fake)
		cfg := &cluster.Config{Rest: &rest.Config{Host: server.URL}, ClusterID: "BCS-K8S-00000"}
		mocker = mockey.Mock(cluster.NewConfig).Return(cfg).Build()

		db := testutil.NewDB(GinkgoT())
		recordStore := store.Of(db, RecordMeta)
		appID := "rollout-inst-update-" + stringx.Random(6)
		Expect(build.CreateAppBuildConfig(ctx, db, &build.AppBuildConfig{
			AppID: appID, SourceType: build.SourceTypeImageRegistry, Image: &build.ImageConfig{Name: repo},
		}, "tester")).To(Succeed())
		DeferCleanup(build.DeleteAppBuildConfigs, ctx, db, appID)
		DeferCleanup(func() {
			_, _ = recordStore.DeleteMany(ctx, store.Where("appID", appID))
			_, _ = store.Of(db, ResourceSnapshotMeta).DeleteMany(ctx, store.Where("appID", appID))
		})
		err := recordStore.Create(ctx, &Record{
			AppID:         appID,
			EnvName:       "prod",
			ClusterID:     "BCS-K8S-00000",
			Namespace:     "demo-ns",
			ImageTag:      "v1",
			Replicas:      4,
			LabelSelector: map[string]string{"app": "demo"},
			WorkloadKind:  k8skind.GameDeploy,
			ResourceKeys:  ResourceKeys{{Kind: k8skind.GameDeploy, Name: "demo"}},
			Status:        StatusDeployed,
		})
		Expect(err).NotTo(HaveOccurred())
		deployer = &Deployer{db: db, app: &bkmsapp.Application{ID: appID}, podManager: &podManager{}}
	})

	AfterEach(func() {
		mocker.UnPatch()
		server.Close()
	})

	DescribeTable("rejects image source changes before touching the rollout or workload", func(
		oldPullCfgHash string, image build.ImageConfig,
	) {
		fake.rollouts["demo"] = leftoverRollout()
		fake.gameDeploys["demo"] = gameDeployWithImage(map[string]any{"rollout": "true"})
		// 模拟上次完整部署时保存的拉取配置哈希，空值代表旧版部署记录
		Expect(store.Of(deployer.db, RecordMeta).Update(ctx, &Record{ImagePullCfgHash: oldPullCfgHash},
			store.UpdateSelected("imagePullCfgHash"), store.Where("appID", deployer.app.ID))).To(Succeed())
		cfg, err := build.GetAppBuildConfig(ctx, deployer.db, deployer.app.ID)
		Expect(err).NotTo(HaveOccurred())
		cfg.Image = &image
		Expect(build.UpdateAppBuildConfig(ctx, deployer.db, cfg, "tester")).To(Succeed())

		_, err = deployer.UpdateInstances(ctx, "prod", "", "v2", "", "", nil)
		Expect(errors.Is(err, ErrImageRepoChanged)).To(BeTrue())
		Expect(fake.requestsWith(http.MethodDelete)).To(BeEmpty())
		Expect(fake.requestsWith(http.MethodPatch)).To(BeEmpty())
	},
		Entry("repository changed on a legacy deployment", "", build.ImageConfig{Name: "repo/new"}),
		Entry("password rotated", secret.GeneratePullCfgHash(repo, "reader", "old"),
			build.ImageConfig{Name: repo, Username: "reader", Password: "new"}),
		Entry("credentials removed", secret.GeneratePullCfgHash(repo, "reader", "old"), build.ImageConfig{Name: repo}),
		Entry("credential boundaries changed", secret.GeneratePullCfgHash(repo, "reader", "secret"),
			build.ImageConfig{Name: repo, Username: "readers", Password: "ecret"}),
	)

	It("cleans up the rollout before updating all instances and releases the injected partition", func() {
		fake.staleWebhook = true
		fake.rollouts["demo"] = leftoverRollout()
		fake.gameDeploys["demo"] = gameDeployWithImage(map[string]any{"rollout": "true", "app": "demo"})

		deployID, err := deployer.UpdateInstances(ctx, "prod", "", "v2", "InplaceUpdate", "", nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(deployID).NotTo(BeEmpty())

		Expect(fake.rollouts).NotTo(HaveKey("demo"))
		Expect(
			fake.gameDeploys["demo"]["metadata"].(map[string]any)["labels"],
		).To(Equal(map[string]any{"app": "demo"}))
		Expect(mainImage()).To(Equal(repo + ":v2"))
		Expect(gameDeploySpec()["updateStrategy"]).To(HaveKeyWithValue("partition", BeNumerically("==", 0)))
	})

	It("restores the grayscale partition after cleaning up the rollout", func() {
		fake.staleWebhook = true
		fake.rollouts["demo"] = leftoverRollout()
		fake.gameDeploys["demo"] = gameDeployWithImage(map[string]any{"rollout": "true"})
		for _, name := range []string{"demo-0", "demo-1", "demo-2", "demo-3"} {
			fake.pods[name] = map[string]any{
				"apiVersion": "v1", "kind": "Pod",
				"metadata": map[string]any{"name": name, "annotations": map[string]any{}},
				"spec": map[string]any{
					"containers": []any{map[string]any{"name": "main", "image": repo + ":v1"}},
				},
				"status": map[string]any{"phase": "Running"},
			}
		}

		deployID, err := deployer.UpdateInstances(ctx, "prod", "", "v2", "", "", []string{"demo-0"})
		Expect(err).NotTo(HaveOccurred())
		Expect(deployID).To(BeEmpty())

		Expect(fake.rollouts).NotTo(HaveKey("demo"))
		Expect(mainImage()).To(Equal(repo + ":v2"))
		// 4 个实例灰度 1 个，保留 3 个旧版本
		Expect(gameDeploySpec()["updateStrategy"]).To(HaveKeyWithValue("partition", BeNumerically("==", 3)))
	})

	It("releases the injected partition when retrying after a previous attempt deleted the rollout", func() {
		// 上一次尝试已删除 Rollout 与标签，但纠正 partition 前失败；webhook 缓存仍未同步
		fake.staleWebhook = true
		fake.gameDeploys["demo"] = gameDeployWithImage(map[string]any{"app": "demo"})

		_, err := deployer.UpdateInstances(ctx, "prod", "", "v2", "", "", nil)
		Expect(err).NotTo(HaveOccurred())

		Expect(mainImage()).To(Equal(repo + ":v2"))
		Expect(gameDeploySpec()["updateStrategy"]).To(HaveKeyWithValue("partition", BeNumerically("==", 0)))
		Expect(fake.requestsWith(http.MethodPatch)).To(HaveLen(2))
	})

	It("resets the partition left by a grayscale update on a rolling full update", func() {
		fake.gameDeploys["demo"] = gameDeployWithImage(map[string]any{"app": "demo"})
		gameDeploySpec()["updateStrategy"].(map[string]any)["partition"] = int64(3)

		_, err := deployer.UpdateInstances(ctx, "prod", "", "v2", "RollingUpdate", "", nil)
		Expect(err).NotTo(HaveOccurred())

		Expect(gameDeploySpec()["updateStrategy"]).To(And(
			HaveKeyWithValue("type", "RollingUpdate"),
			HaveKeyWithValue("partition", BeNumerically("==", 0)),
		))
		Expect(fake.requestsWith(http.MethodPatch)).To(HaveLen(1))
	})

	It("marks the deploy source on the record of a full update", func() {
		fake.gameDeploys["demo"] = gameDeployWithImage(map[string]any{"app": "demo"})

		deployID, err := deployer.UpdateInstances(
			ctx, "prod", "", "v2", "InplaceUpdate", DeploySourceCrossEnvDeploy, nil,
		)
		Expect(err).NotTo(HaveOccurred())

		record, err := GetRecord(ctx, deployer.db, deployer.app.ID, deployID)
		Expect(err).NotTo(HaveOccurred())
		Expect(record.Extras).To(HaveKeyWithValue(ExtraKeyDeploySource, DeploySourceCrossEnvDeploy))
		Expect(record.UpdateStrategy).To(Equal("InplaceUpdate"))
	})

	It("only patches the image without a leftover rollout", func() {
		fake.gameDeploys["demo"] = gameDeployWithImage(map[string]any{"app": "demo"})

		_, err := deployer.UpdateInstances(ctx, "prod", "", "v2", "", "", nil)
		Expect(err).NotTo(HaveOccurred())

		Expect(mainImage()).To(Equal(repo + ":v2"))
		Expect(fake.requestsWith(http.MethodDelete)).To(BeEmpty())
		Expect(fake.requestsWith(http.MethodPatch)).To(HaveLen(1))
	})

	It("fails without patching the workload when deleting the rollout fails", func() {
		fake.failRolloutDelete = true
		fake.rollouts["demo"] = leftoverRollout()
		fake.gameDeploys["demo"] = gameDeployWithImage(map[string]any{"rollout": "true"})

		_, err := deployer.UpdateInstances(ctx, "prod", "", "v2", "", "", nil)
		Expect(err).To(MatchError(ContainSubstring("clean up rollout")))
		Expect(mainImage()).To(Equal(repo + ":v1"))
		Expect(fake.requestsWith(http.MethodPatch)).To(BeEmpty())
	})
})
