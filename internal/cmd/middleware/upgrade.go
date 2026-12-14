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

package middleware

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

// UpgradeOptions holds parameters for "middleware upgrade".
//
// UpgradeOptions 保存 middleware upgrade 子命令的所有参数。
type UpgradeOptions struct {
	Config    *config.Config
	Name      string        // positional arg / 位置参数
	Namespace string        // --namespace / -n
	ToVersion string        // --to-version（required / 必填）
	Baseline  string        // --baseline（optional / 可选，默认保持当前 baseline）
	Wait      time.Duration // --wait（optional / 可选）
	// Client is injected in tests; nil means use client.New(cfg).
	//
	// Client 在测试中注入；为 nil 时使用 client.New(cfg)。
	Client sigs.Client
}

// NewCmdUpgrade returns the middleware upgrade command.
//
// 返回 middleware upgrade 子命令。
func NewCmdUpgrade(cfg *config.Config) *cobra.Command {
	o := &UpgradeOptions{Config: cfg}

	cmd := &cobra.Command{
		Use:     "middleware <name>",
		Aliases: []string{"mw", "mid"},
		Short:   lang.T("升级 Middleware 实例到指定版本", "Upgrade a Middleware instance to the specified version"),
		Long: lang.T(
			"通过注解提交升级。同一目标正在升级时复用已有请求。使用 --wait 等待目标版本及基线可用，并查看升级失败原因。",
			"Submit an upgrade via annotations. Reuse an active request for the same target. Use --wait to wait for the requested version and baseline to become available and report upgrade errors.",
		),
		Example: `  # 升级到指定版本 / Upgrade to a version
  saola upgrade middleware my-redis --to-version 7.2.1

  # 同时切换 baseline / Also switch baseline
  saola upgrade middleware my-redis --to-version 7.2.1 --baseline redis-standalone-v2

  # 升级并等待完成 / Upgrade and wait for completion
  saola upgrade middleware my-redis --to-version 7.2.1 --wait 5m

  # 使用别名 / Using alias
  saola upgrade mw my-redis --to-version 7.2.1 -n production`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Name = args[0]
			return o.Run(cmd.Context())
		},
	}

	cmd.Flags().StringVarP(&o.Namespace, "namespace", "n", "", lang.T("目标命名空间", "Target namespace"))
	cmd.Flags().StringVar(&o.ToVersion, "to-version", "", lang.T("目标版本号（必填）", "Target version (required)"))
	cmd.Flags().StringVar(&o.Baseline, "baseline", "", lang.T("目标 baseline 名称（可选，默认保持当前值）", "Target baseline name (optional, defaults to current value)"))
	cmd.Flags().DurationVar(&o.Wait, "wait", 0, lang.T("等待升级完成的超时（如 5m，0 不等待）", "Poll timeout for upgrade completion (e.g. 5m, 0 = no wait)"))
	_ = cmd.MarkFlagRequired("to-version")

	return cmd
}

// Run executes the upgrade logic.
//
// 执行升级逻辑：获取对象 → 校验状态 → 设置 annotation → Patch → 可选轮询等待。
func (o *UpgradeOptions) Run(ctx context.Context) error {
	ns, err := o.Config.ResolveNamespace(o.Namespace, "")
	if err != nil {
		return err
	}

	// 2. Initialize k8s client.
	//
	// 初始化 k8s client。
	cli := o.Client
	if cli == nil {
		var initErr error
		cli, initErr = client.New(o.Config).Get()
		if initErr != nil {
			return fmt.Errorf("create k8s client: %w", initErr)
		}
	}

	// 3. Fetch the current Middleware CR.
	//
	// 获取当前 Middleware CR。
	mw, err := zeusk8s.GetMiddleware(ctx, cli, o.Name, ns)
	if err != nil {
		return fmt.Errorf("get middleware %s/%s: %w", ns, o.Name, err)
	}

	return cmdutil.RunUpgrade(ctx, cli, mw, o.ToVersion, o.Baseline, o.Wait)
}
