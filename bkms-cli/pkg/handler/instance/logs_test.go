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

package instance

import (
	"context"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/mock"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client/mocks"
)

var _ = Describe("LogsOptions.Validate", func() {
	validOpts := func() LogsOptions {
		return LogsOptions{
			AppID:      "demo",
			EnvName:    "test",
			InstanceID: "pod-1",
		}
	}

	It("accepts valid options", func() {
		opts := validOpts()
		Expect(opts.Validate()).NotTo(HaveOccurred())
	})

	It("rejects missing required fields", func() {
		opts := LogsOptions{}
		Expect(opts.Validate()).To(HaveOccurred())
	})

	It("rejects invalid pod names", func() {
		opts := validOpts()
		opts.InstanceID = "Pod_1"
		Expect(opts.Validate()).To(MatchError(ContainSubstring("must be a valid pod name")))
	})

	It("accepts tail lines down to 1", func() {
		opts := validOpts()
		opts.TailLines = 1
		Expect(opts.Validate()).NotTo(HaveOccurred())
	})

	It("rejects tail lines above 2000", func() {
		opts := validOpts()
		opts.TailLines = 2001
		Expect(opts.Validate()).To(MatchError(ContainSubstring("tail lines must be in range")))
	})

	It("rejects --previous together with --follow", func() {
		opts := validOpts()
		opts.Follow = true
		opts.Previous = true
		Expect(opts.Validate()).To(MatchError(ContainSubstring("--previous cannot be used together with --follow")))
	})

	It("rejects --follow together with --download", func() {
		opts := validOpts()
		opts.Follow = true
		opts.Download = true
		Expect(opts.Validate()).To(MatchError(ContainSubstring("--follow cannot be used together with --download")))
	})

	It("rejects --output-file without --download", func() {
		opts := validOpts()
		opts.OutputFile = "x.log"
		Expect(
			opts.Validate(),
		).To(MatchError(ContainSubstring("--output-file can only be used together with --download")))
	})
})

var _ = Describe("ListLogs", func() {
	const (
		appID      = "demo"
		envName    = "test"
		instanceID = "pod-1"
	)

	var (
		ctx context.Context
		cli *mocks.MockClient
	)

	BeforeEach(func() {
		ctx = context.Background()
		cli = mocks.NewMockClient(GinkgoT())
	})

	It("lists logs with default tail lines", func() {
		cli.EXPECT().
			ListAppInstanceLogs(ctx, appID, envName, instanceID, client.ListAppInstanceLogsOptions{
				Previous:  false,
				TailLines: DefaultTailLines,
			}).
			Return([]client.LogEntry{{Timestamp: "t1", Content: "hello"}}, nil)

		entries, err := ListLogs(ctx, cli, LogsOptions{
			AppID: appID, EnvName: envName, InstanceID: instanceID,
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(entries).To(Equal([]client.LogEntry{{Timestamp: "t1", Content: "hello"}}))
	})

	It("passes tail lines and previous through", func() {
		cli.EXPECT().
			ListAppInstanceLogs(ctx, appID, envName, instanceID, client.ListAppInstanceLogsOptions{
				Previous:  true,
				TailLines: 100,
			}).
			Return(nil, nil)

		_, err := ListLogs(ctx, cli, LogsOptions{
			AppID: appID, EnvName: envName, InstanceID: instanceID,
			TailLines: 100, Previous: true,
		})

		Expect(err).NotTo(HaveOccurred())
	})
})

var _ = Describe("entriesAfterCursor", func() {
	entries := []client.LogEntry{
		{Timestamp: "t1", Content: "a"},
		{Timestamp: "t2", Content: "b"},
		{Timestamp: "t3", Content: "c"},
	}

	It("returns entries after the cursor", func() {
		cursor := &entries[1]
		Expect(entriesAfterCursor(entries, cursor)).To(Equal(entries[2:]))
	})

	It("returns all entries when cursor is nil", func() {
		Expect(entriesAfterCursor(entries, nil)).To(Equal(entries))
	})

	It("returns all entries when cursor is not found", func() {
		cursor := &client.LogEntry{Timestamp: "tX", Content: "x"}
		Expect(entriesAfterCursor(entries, cursor)).To(Equal(entries))
	})

	It("returns empty slice when cursor is the last entry", func() {
		cursor := &entries[2]
		Expect(entriesAfterCursor(entries, cursor)).To(BeEmpty())
	})
})

var _ = Describe("lastLogEntry", func() {
	It("returns the last entry", func() {
		entries := []client.LogEntry{{Timestamp: "t1"}, {Timestamp: "t2"}}
		Expect(lastLogEntry(entries)).To(Equal(&client.LogEntry{Timestamp: "t2"}))
	})

	It("returns nil for empty list", func() {
		Expect(lastLogEntry(nil)).To(BeNil())
	})
})

var _ = Describe("FollowLogs", func() {
	const (
		appID      = "demo"
		envName    = "test"
		instanceID = "pod-1"
	)

	var cli *mocks.MockClient

	BeforeEach(func() {
		cli = mocks.NewMockClient(GinkgoT())
	})

	It("polls for new entries until the context is cancelled", func() {
		ctx, cancel := context.WithCancel(context.Background())

		// Once 限定首次期望只匹配一次：若后续轮询命中首次期望，cancel 将永不执行
		first := client.ListAppInstanceLogsOptions{Previous: false, TailLines: DefaultFollowTailLines}
		window := client.ListAppInstanceLogsOptions{Previous: false, TailLines: followWindowTailLines}

		cli.EXPECT().
			ListAppInstanceLogs(mock.Anything, appID, envName, instanceID, first).
			Once().
			Return([]client.LogEntry{{Timestamp: "t1", Content: "a"}}, nil)
		cli.EXPECT().
			ListAppInstanceLogs(mock.Anything, appID, envName, instanceID, window).
			Run(func(_ context.Context, _, _, _ string, _ client.ListAppInstanceLogsOptions) {
				cancel()
			}).
			Return([]client.LogEntry{
				{Timestamp: "t1", Content: "a"},
				{Timestamp: "t2", Content: "b"},
			}, nil)

		err := FollowLogs(ctx, cli, LogsOptions{
			AppID: appID, EnvName: envName, InstanceID: instanceID, Follow: true,
		})

		Expect(err).NotTo(HaveOccurred())
	})

	It("returns the request error when a poll fails", func() {
		ctx := context.Background()

		first := client.ListAppInstanceLogsOptions{Previous: false, TailLines: DefaultFollowTailLines}
		cli.EXPECT().
			ListAppInstanceLogs(mock.Anything, appID, envName, instanceID, first).
			Return(nil, errors.New("boom"))

		err := FollowLogs(ctx, cli, LogsOptions{
			AppID: appID, EnvName: envName, InstanceID: instanceID, Follow: true,
		})

		Expect(err).To(MatchError(ContainSubstring("boom")))
	})

	It("exits silently when cancelled during the initial request", func() {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		cancel()

		first := client.ListAppInstanceLogsOptions{Previous: false, TailLines: DefaultFollowTailLines}
		cli.EXPECT().
			ListAppInstanceLogs(mock.Anything, appID, envName, instanceID, first).
			Return(nil, context.Canceled)

		err := FollowLogs(ctx, cli, LogsOptions{
			AppID: appID, EnvName: envName, InstanceID: instanceID, Follow: true,
		})

		Expect(err).NotTo(HaveOccurred())
	})

	It("exits silently when cancelled while a poll request is in flight", func() {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		first := client.ListAppInstanceLogsOptions{Previous: false, TailLines: DefaultFollowTailLines}
		window := client.ListAppInstanceLogsOptions{Previous: false, TailLines: followWindowTailLines}

		cli.EXPECT().
			ListAppInstanceLogs(mock.Anything, appID, envName, instanceID, first).
			Once().
			Return([]client.LogEntry{{Timestamp: "t1", Content: "a"}}, nil)
		cli.EXPECT().
			ListAppInstanceLogs(mock.Anything, appID, envName, instanceID, window).
			Run(func(_ context.Context, _, _, _ string, _ client.ListAppInstanceLogsOptions) {
				cancel()
			}).
			Return(nil, context.Canceled)

		err := FollowLogs(ctx, cli, LogsOptions{
			AppID: appID, EnvName: envName, InstanceID: instanceID, Follow: true,
		})

		Expect(err).NotTo(HaveOccurred())
	})
})

var _ = Describe("DownloadLogs", func() {
	const (
		appID      = "demo"
		envName    = "test"
		instanceID = "pod-1"
	)

	var (
		ctx context.Context
		cli *mocks.MockClient
		dir string
	)

	BeforeEach(func() {
		ctx = context.Background()
		cli = mocks.NewMockClient(GinkgoT())
		dir = GinkgoT().TempDir()
	})

	It("downloads logs to the given output file", func() {
		target := filepath.Join(dir, "pod.log")
		cli.EXPECT().
			DownloadAppInstanceLogs(ctx, appID, envName, instanceID, client.DownloadAppInstanceLogsOptions{}).
			Return(&client.DownloadAppInstanceLogsOutput{
				Content:  []byte("line1\nline2\n"),
				Filename: "pod-1.log",
			}, nil)

		path, err := DownloadLogs(ctx, cli, LogsOptions{
			AppID: appID, EnvName: envName, InstanceID: instanceID,
			Download: true, OutputFile: target,
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(path).To(Equal(target))
		content, err := os.ReadFile(target)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(content)).To(Equal("line1\nline2\n"))
	})

	It("falls back to the server-provided filename", func() {
		cli.EXPECT().
			DownloadAppInstanceLogs(ctx, appID, envName, instanceID, client.DownloadAppInstanceLogsOptions{}).
			Return(&client.DownloadAppInstanceLogsOutput{
				Content:  []byte("line1\n"),
				Filename: "pod-1.log",
			}, nil)

		// 服务端文件名落在当前工作目录，切到临时目录避免污染仓库
		prevDir, err := os.Getwd()
		Expect(err).NotTo(HaveOccurred())
		Expect(os.Chdir(dir)).NotTo(HaveOccurred())
		defer func() { _ = os.Chdir(prevDir) }()

		path, err := DownloadLogs(ctx, cli, LogsOptions{
			AppID: appID, EnvName: envName, InstanceID: instanceID,
			Download: true,
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(path).To(Equal("pod-1.log"))
		content, err := os.ReadFile(filepath.Join(dir, "pod-1.log"))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(content)).To(Equal("line1\n"))
	})
})
