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

package topology

import (
	"context"
	"sync"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"helm.sh/helm/v3/pkg/action"
	"helm.sh/helm/v3/pkg/storage/driver"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	helminfra "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/helm"
	k8sclient "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/cluster"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/discovery"
	k8skind "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/kind"
)

var _ = Describe("Refresher helpers", func() {
	Describe("hasOwnerRef", func() {
		It("should return true when ownerReference matches", func() {
			obj := &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "apps/v1",
				"kind":       "ReplicaSet",
				"metadata": map[string]any{
					"name":      "nginx-abc123",
					"namespace": "default",
					"ownerReferences": []any{
						map[string]any{
							"apiVersion": "apps/v1",
							"kind":       "Deployment",
							"name":       "nginx",
							"uid":        "12345",
						},
					},
				},
			}}

			Expect(hasOwnerRef(obj, "Deployment", "nginx")).To(BeTrue())
		})

		It("should return false when ownerReference does not match", func() {
			obj := &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "apps/v1",
				"kind":       "ReplicaSet",
				"metadata": map[string]any{
					"name":      "nginx-abc123",
					"namespace": "default",
					"ownerReferences": []any{
						map[string]any{
							"apiVersion": "apps/v1",
							"kind":       "Deployment",
							"name":       "nginx",
							"uid":        "12345",
						},
					},
				},
			}}

			Expect(hasOwnerRef(obj, "Deployment", "other-deploy")).To(BeFalse())
			Expect(hasOwnerRef(obj, "StatefulSet", "nginx")).To(BeFalse())
		})

		It("should return false when no ownerReferences exist", func() {
			obj := &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "v1",
				"kind":       "ConfigMap",
				"metadata": map[string]any{
					"name":      "my-cm",
					"namespace": "default",
				},
			}}

			Expect(hasOwnerRef(obj, "Deployment", "nginx")).To(BeFalse())
		})
	})
})

var _ = Describe("supplementOwnerRefChain", func() {
	var (
		ctx              context.Context
		refresher        *Refresher
		clusterResources map[string]*unstructured.Unstructured
		mu               sync.Mutex
		mocker           *mockey.Mocker
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		refresher = &Refresher{}
		clusterResources = make(map[string]*unstructured.Unstructured)
		mu = sync.Mutex{}

		cfg := &cluster.Config{ClusterID: "test-cluster"}
		mocker = mockey.Mock(cluster.NewConfig).Return(cfg).Build()
	})

	AfterEach(func() {
		mocker.Release()
	})

	Describe("Deployment scenario", func() {
		It("should supplement only ReplicaSet without Pod", func() {
			mockey.PatchConvey("deploy supplements RS only", GinkgoT(), func() {
				clusterResources[ResourceKey(k8skind.Deploy, "default", "nginx")] = &unstructured.Unstructured{
					Object: map[string]any{
						"apiVersion": "apps/v1",
						"kind":       "Deployment",
						"metadata": map[string]any{
							"name":      "nginx",
							"namespace": "default",
						},
						"spec": map[string]any{
							"selector": map[string]any{
								"matchLabels": map[string]any{
									"app": "nginx",
								},
							},
						},
					},
				}

				mockGVR := &schema.GroupVersionResource{
					Group: "apps", Version: "v1", Resource: "replicasets",
				}
				mockey.Mock(discovery.GetGroupVersionResource).Return(mockGVR, nil).Build()
				mockey.Mock(k8sclient.NewWithGVR).Return(&k8sclient.Client{}).Build()

				// 模拟 List 返回一个属于 nginx Deployment 的活跃 RS
				rsList := &unstructured.UnstructuredList{
					Items: []unstructured.Unstructured{
						{Object: map[string]any{
							"apiVersion": "apps/v1",
							"kind":       "ReplicaSet",
							"metadata": map[string]any{
								"name":      "nginx-rs-abc",
								"namespace": "default",
								"ownerReferences": []any{
									map[string]any{
										"apiVersion": "apps/v1",
										"kind":       "Deployment",
										"name":       "nginx",
										"uid":        "deploy-uid-1",
									},
								},
							},
							"spec": map[string]any{
								"replicas": int64(2),
							},
						}},
						// 不活跃的 RS（replicas=0），应被过滤
						{Object: map[string]any{
							"apiVersion": "apps/v1",
							"kind":       "ReplicaSet",
							"metadata": map[string]any{
								"name":      "nginx-rs-old",
								"namespace": "default",
								"ownerReferences": []any{
									map[string]any{
										"apiVersion": "apps/v1",
										"kind":       "Deployment",
										"name":       "nginx",
										"uid":        "deploy-uid-1",
									},
								},
							},
							"spec": map[string]any{
								"replicas": int64(0),
							},
						}},
					},
				}
				mockey.Mock((*k8sclient.Client).List).Return(rsList, nil).Build()

				entry := ResourceEntry{
					Kind: k8skind.Deploy, Namespace: "default", Name: "nginx",
				}
				clusterCfg := cluster.NewConfig("test-cluster")
				err := refresher.supplementOwnerRefChain(
					ctx, clusterCfg, "default", entry, clusterResources, &mu,
				)

				Expect(err).NotTo(HaveOccurred())

				// 活跃 RS 应被补充到 clusterResources
				rsKey := ResourceKey(k8skind.RS, "default", "nginx-rs-abc")
				Expect(clusterResources).To(HaveKey(rsKey))

				// 不活跃 RS 不应被补充
				oldRSKey := ResourceKey(k8skind.RS, "default", "nginx-rs-old")
				Expect(clusterResources).NotTo(HaveKey(oldRSKey))

				// Pod 不应被补充（由 Builder 实时发现）
				for key := range clusterResources {
					Expect(key).NotTo(ContainSubstring("Pod/"))
				}
			})
		})
		It("should supplement ReplicaSet from the workload namespace when it differs from env namespace", func() {
			mockey.PatchConvey("deploy in escaped namespace", GinkgoT(), func() {
				const escapedNS = "kruise-system"
				clusterResources[ResourceKey(k8skind.Deploy, escapedNS, "kruise")] = &unstructured.Unstructured{
					Object: map[string]any{"metadata": map[string]any{"name": "kruise", "namespace": escapedNS}},
				}
				mockey.Mock(discovery.GetGroupVersionResource).Return(
					&schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "replicasets"}, nil,
				).Build()
				mockey.Mock(k8sclient.NewWithGVR).Return(&k8sclient.Client{}).Build()

				var listedNS string
				mockey.Mock((*k8sclient.Client).List).To(func(
					_ *k8sclient.Client, _ context.Context, ns string, _ metav1.ListOptions,
				) (*unstructured.UnstructuredList, error) {
					listedNS = ns
					return &unstructured.UnstructuredList{Items: []unstructured.Unstructured{{Object: map[string]any{
						"metadata": map[string]any{
							"name": "kruise-rs", "namespace": escapedNS,
							"ownerReferences": []any{map[string]any{"kind": k8skind.Deploy, "name": "kruise"}},
						},
						"spec": map[string]any{"replicas": int64(1)},
					}}}}, nil
				}).Build()

				entry := ResourceEntry{Kind: k8skind.Deploy, Namespace: escapedNS, Name: "kruise"}
				err := refresher.supplementOwnerRefChain(
					ctx,
					cluster.NewConfig("test-cluster"),
					"env-ns",
					entry,
					clusterResources,
					&mu,
				)
				Expect(err).NotTo(HaveOccurred())
				Expect(listedNS).To(Equal(escapedNS))
				Expect(clusterResources).To(HaveKey(ResourceKey(k8skind.RS, escapedNS, "kruise-rs")))
			})
		})
	})

	Describe("CronJob scenario", func() {
		It("should supplement only Job without Pod", func() {
			mockey.PatchConvey("cronjob supplements Job only", GinkgoT(), func() {
				clusterResources[ResourceKey(k8skind.CJ, "default", "my-cj")] = &unstructured.Unstructured{
					Object: map[string]any{
						"apiVersion": "batch/v1",
						"kind":       "CronJob",
						"metadata": map[string]any{
							"name":      "my-cj",
							"namespace": "default",
						},
						"spec": map[string]any{
							"selector": map[string]any{
								"matchLabels": map[string]any{
									"app": "my-cj",
								},
							},
						},
					},
				}

				mockGVR := &schema.GroupVersionResource{
					Group: "batch", Version: "v1", Resource: "jobs",
				}
				mockey.Mock(discovery.GetGroupVersionResource).Return(mockGVR, nil).Build()
				mockey.Mock(k8sclient.NewWithGVR).Return(&k8sclient.Client{}).Build()

				jobList := &unstructured.UnstructuredList{
					Items: []unstructured.Unstructured{
						{Object: map[string]any{
							"apiVersion": "batch/v1",
							"kind":       "Job",
							"metadata": map[string]any{
								"name":      "my-cj-12345",
								"namespace": "default",
								"ownerReferences": []any{
									map[string]any{
										"apiVersion": "batch/v1",
										"kind":       "CronJob",
										"name":       "my-cj",
										"uid":        "cj-uid-1",
									},
								},
							},
						}},
					},
				}
				mockey.Mock((*k8sclient.Client).List).Return(jobList, nil).Build()

				entry := ResourceEntry{
					Kind: k8skind.CJ, Namespace: "default", Name: "my-cj",
				}
				clusterCfg := cluster.NewConfig("test-cluster")
				err := refresher.supplementOwnerRefChain(
					ctx, clusterCfg, "default", entry, clusterResources, &mu,
				)

				Expect(err).NotTo(HaveOccurred())

				// Job 应被补充到 clusterResources
				jobKey := ResourceKey(k8skind.Job, "default", "my-cj-12345")
				Expect(clusterResources).To(HaveKey(jobKey))

				// Pod 不应被补充
				for key := range clusterResources {
					Expect(key).NotTo(ContainSubstring("Pod/"))
				}
			})
		})
	})

	Describe("workloads without intermediate layer", func() {
		It("should not supplement any resource for StatefulSet", func() {
			entry := ResourceEntry{
				Kind: k8skind.STS, Namespace: "default", Name: "my-sts",
			}
			clusterCfg := cluster.NewConfig("test-cluster")
			err := refresher.supplementOwnerRefChain(
				ctx, clusterCfg, "default", entry, clusterResources, &mu,
			)

			Expect(err).NotTo(HaveOccurred())
			Expect(clusterResources).To(BeEmpty())
		})

		It("should not supplement any resource for DaemonSet", func() {
			entry := ResourceEntry{
				Kind: k8skind.DS, Namespace: "default", Name: "my-ds",
			}
			clusterCfg := cluster.NewConfig("test-cluster")
			err := refresher.supplementOwnerRefChain(
				ctx, clusterCfg, "default", entry, clusterResources, &mu,
			)

			Expect(err).NotTo(HaveOccurred())
			Expect(clusterResources).To(BeEmpty())
		})

		It("should not supplement any resource for unregistered kind", func() {
			entry := ResourceEntry{
				Kind: k8skind.SVC, Namespace: "default", Name: "my-svc",
			}
			clusterCfg := cluster.NewConfig("test-cluster")
			err := refresher.supplementOwnerRefChain(
				ctx, clusterCfg, "default", entry, clusterResources, &mu,
			)

			Expect(err).NotTo(HaveOccurred())
			Expect(clusterResources).To(BeEmpty())
		})
	})
})

var _ = Describe("Refresher", func() {
	Describe("Refresh", func() {
		var (
			ctx       context.Context
			db        *mongo.Database
			snapshots *ResourceSnapshotStore
		)

		BeforeEach(func() {
			ctx = testutil.NewDefaultTenantContext()
			// 使用真实测试数据库，用例结束后清空测试数据
			db = testutil.NewDB(GinkgoT())
			snapshots = testutil.NewStore(GinkgoT(), ResourceSnapshotMeta)
		})

		AfterEach(func() {
			Expect(testutil.CleanupMetaColl(ResourceSnapshotMeta)).To(Succeed())
		})

		It("should generate success snapshot when all declared resources exist", func() {
			refresher := NewRefresher(db)

			mockey.PatchConvey("all-declared-resources-exist", GinkgoT(), func() {
				cfg := &cluster.Config{ClusterID: "test-cluster"}
				mockey.Mock(cluster.NewConfig).Return(cfg).Build()
				mockey.Mock(discovery.GetK8sResource).Return(
					&discovery.K8sResource{
						GVR:        schema.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"},
						Namespaced: true,
					}, nil,
				).Build()
				mockey.Mock(k8sclient.NewWithGVR).Return(&k8sclient.Client{}).Build()
				mockey.Mock((*k8sclient.Client).Get).Return(&unstructured.Unstructured{Object: map[string]any{
					"apiVersion": "v1",
					"kind":       k8skind.CM,
					"metadata": map[string]any{
						"name":      "existing-cm",
						"namespace": "default",
					},
				}}, nil).Build()

				err := refresher.Refresh(ctx, RefreshArgs{
					AppID:     "test-app",
					EnvName:   "dev",
					ClusterID: "test-cluster",
					Namespace: "default",
					ResourceKeys: []ResourceKeyEntry{
						{Kind: k8skind.CM, Name: "existing-cm"},
					},
				})
				Expect(err).NotTo(HaveOccurred())

				// 直接从真实数据库回读 snapshot 断言
				got, err := FindSnapshot(ctx, snapshots, "test-app", "dev", "")
				Expect(err).NotTo(HaveOccurred())
				Expect(got).NotTo(BeNil())
				Expect(got.RefreshStatus).To(Equal(RefreshStatusSuccess))
				Expect(got.WarningSummary).To(BeEmpty())
				// 首次刷新：DataVersion 从初始 0 推进到 1
				Expect(got.DataVersion).To(Equal(int64(1)))
				Expect(got.RefreshedAt).NotTo(BeZero())
				Expect(got.Resources).To(HaveLen(1))
				Expect(got.Resources[0].Name).To(Equal("existing-cm"))
			})
		})

		It("should keep declared resources in snapshot when some resources are missing", func() {
			refresher := NewRefresher(db)

			mockey.PatchConvey("appmodel-keeps-missing-declared-resources", GinkgoT(), func() {
				cfg := &cluster.Config{ClusterID: "test-cluster"}
				mockey.Mock(cluster.NewConfig).Return(cfg).Build()
				mockey.Mock(discovery.GetK8sResource).Return(
					&discovery.K8sResource{
						GVR:        schema.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"},
						Namespaced: true,
					}, nil,
				).Build()
				mockey.Mock(k8sclient.NewWithGVR).Return(&k8sclient.Client{}).Build()
				mockey.Mock((*k8sclient.Client).Get).To(func(
					_ *k8sclient.Client, _ context.Context, _, name string, _ metav1.GetOptions,
				) (*unstructured.Unstructured, error) {
					if name == "existing-cm" {
						return &unstructured.Unstructured{Object: map[string]any{
							"apiVersion": "v1",
							"kind":       k8skind.CM,
							"metadata": map[string]any{
								"name":      "existing-cm",
								"namespace": "default",
							},
						}}, nil
					}
					return nil, k8sclient.ErrResourceNotFound
				}).Build()

				err := refresher.Refresh(ctx, RefreshArgs{
					AppID:     "test-app",
					EnvName:   "dev",
					ClusterID: "test-cluster",
					Namespace: "default",
					ResourceKeys: []ResourceKeyEntry{
						{Kind: k8skind.CM, Name: "existing-cm"},
						{Kind: k8skind.CM, Name: "missing-cm"},
					},
				})
				Expect(err).NotTo(HaveOccurred())

				got, err := FindSnapshot(ctx, snapshots, "test-app", "dev", "")
				Expect(err).NotTo(HaveOccurred())
				Expect(got).NotTo(BeNil())
				Expect(got.RefreshStatus).To(Equal(RefreshStatusSuccess))
				Expect(got.WarningSummary).To(BeEmpty())
				Expect(got.DataVersion).To(Equal(int64(1)))
				Expect(got.Resources).To(HaveLen(2))
				Expect(got.Resources[0].Name).To(Equal("existing-cm"))
				Expect(got.Resources[1].Name).To(Equal("missing-cm"))
			})
		})

		It("should keep previous snapshot when helm release is not found", func() {
			previousSnapshot := &ResourceSnapshot{
				AppID:         "test-app",
				EnvName:       "dev",
				ClusterID:     "test-cluster",
				Namespace:     "default",
				DataVersion:   3,
				RefreshStatus: RefreshStatusSuccess,
				Resources: []ResourceEntry{
					{Kind: k8skind.CM, Namespace: "default", Name: "existing-cm"},
				},
			}
			err := SaveWithVersion(ctx, snapshots, previousSnapshot, 2)
			Expect(err).NotTo(HaveOccurred())

			refresher := NewRefresher(db)

			mockey.PatchConvey("helm-release-not-found", GinkgoT(), func() {
				mockey.Mock(helminfra.NewActionConfiguration).Return(&action.Configuration{}, nil).Build()
				mockey.Mock(helminfra.GetReleaseManifest).Return(
					"", errors.Wrap(driver.ErrReleaseNotFound, "wrapped release error"),
				).Build()

				refreshErr := refresher.Refresh(ctx, RefreshArgs{
					AppID:       "test-app",
					EnvName:     "dev",
					ClusterID:   "test-cluster",
					Namespace:   "default",
					ReleaseName: "missing-release",
				})
				Expect(refreshErr).NotTo(HaveOccurred())

				got, err := FindSnapshot(ctx, snapshots, "test-app", "dev", "")
				Expect(err).NotTo(HaveOccurred())
				Expect(got).NotTo(BeNil())
				Expect(got.DataVersion).To(Equal(int64(3)))
				Expect(got.RefreshStatus).To(Equal(RefreshStatusSuccess))
				Expect(got.WarningSummary).To(BeEmpty())
				Expect(got.Resources).To(HaveLen(1))
				Expect(got.Resources[0].Name).To(Equal("existing-cm"))
			})
		})
	})
})
