/*
Copyright 2025 The OpenSaola Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package operator

import (
	"context"
	"fmt"
	"time"

	"github.com/harmonycloud/saola-cli/internal/client"
	"github.com/harmonycloud/saola-cli/internal/cmdutil"
	"github.com/harmonycloud/saola-cli/internal/config"
	zeusk8s "github.com/harmonycloud/saola-cli/internal/k8s"
	"github.com/harmonycloud/saola-cli/internal/lang"
	"github.com/spf13/cobra"
	sigs "sigs.k8s.io/controller-runtime/pkg/client"
)

// UpgradeOptions holds parameters for "operator upgrade".
//
// UpgradeOptions 保存 "operator upgrade" 命令的参数。
type UpgradeOptions struct {
	Config    *config.Config
	Name      string
	Namespace string
	ToVersion string
	Baseline  string
	Wait      time.Duration
	// Client is injected in tests; nil means use client.New(cfg).
	//
	// Client 在测试中注入；nil 时使用 client.New(cfg) 创建。
	Client sigs.Client
}

// NewCmdUpgrade returns the "operator upgrade" command.
//
// 返回 "operator upgrade" 子命令。
func NewCmdUpgrade(cfg *config.Config) *cobra.Command {
	o := &UpgradeOptions{Config: cfg}

	cmd := &cobra.Command{
		Use:     "operator <name>",
		Aliases: []string{"op"},
		Short:   lang.T("升级 MiddlewareOperator 实例到指定版本", "Upgrade a MiddlewareOperator instance to a specified version"),
		Long: lang.T(
			"通过注解提交升级。同一目标正在升级时复用已有请求。使用 --wait 等待目标版本及基线可用，并查看升级失败原因。",
			"Submit an upgrade via annotations. Reuse an active request for the same target. Use --wait to wait for the requested version and baseline to become available and report upgrade errors.",
		),
		Example: `  # 升级到指定版本 / Upgrade to a specific version
  saola upgrade operator redis-op --to-version 1.2.0 -n my-ns

  # 同时切换 baseline / Also switch baseline
  saola upgrade operator redis-op --to-version 1.2.0 --baseline redis-ha -n my-ns

  # 升级后等待完成 / Wait for upgrade to complete
  saola upgrade op redis-op --to-version 1.2.0 -n my-ns --wait 5m`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Name = args[0]
			return o.Run(cmd.Context())
		},
	}

	cmd.Flags().StringVarP(&o.Namespace, "namespace", "n", "", lang.T("目标命名空间（未全局设置时必填）", "Target namespace (required if not set globally)"))
	cmd.Flags().StringVar(&o.ToVersion, "to-version", "", lang.T("升级目标版本号（必填）", "Target version to upgrade to (required)"))
	cmd.Flags().StringVar(&o.Baseline, "baseline", "", lang.T("升级目标 Baseline 名称（可选，默认保留当前 Baseline）", "Target Baseline name (optional, defaults to current Baseline)"))
	cmd.Flags().DurationVar(&o.Wait, "wait", 0, lang.T("等待升级完成的超时时间（如 5m；0 表示不等待）", "Wait for upgrade to complete (e.g. 5m; 0 = don't wait)"))
	_ = cmd.MarkFlagRequired("to-version")

	return cmd
}

// Run executes the upgrade logic.
//
// Run 执行升级逻辑。
func (o *UpgradeOptions) Run(ctx context.Context) error {
	// Resolve namespace: flag > global config > error.
	//
	// 解析命名空间：flag > 全局配置 > 报错。
	ns := o.Namespace
	if ns == "" {
		ns = o.Config.Namespace
	}
	// MiddlewareOperator requires an explicit namespace to prevent accidental operations
	// across namespaces, as operators manage cluster-wide middleware types.
	//
	// MiddlewareOperator 要求显式指定 namespace，以防止跨 namespace 的误操作，因为 operator 管理的是集群级别的中间件类型。
	if ns == "" {
		return fmt.Errorf("namespace is required: specify --namespace or set SAOLA_NAMESPACE")
	}

	// Use the injected client if provided, otherwise build one from config.
	//
	// 优先使用注入的 client，否则根据 config 创建。
	cli := o.Client
	if cli == nil {
		var buildErr error
		cli, buildErr = client.New(o.Config).Get()
		if buildErr != nil {
			return fmt.Errorf("create k8s client: %w", buildErr)
		}
	}

	// Fetch the MiddlewareOperator instance.
	//
	// 获取 MiddlewareOperator 实例。
	mo, err := zeusk8s.GetMiddlewareOperator(ctx, cli, o.Name, ns)
	if err != nil {
		return fmt.Errorf("get MiddlewareOperator %s/%s: %w", ns, o.Name, err)
	}

	return cmdutil.RunUpgrade(ctx, cli, mo, o.ToVersion, o.Baseline, o.Wait)
}
