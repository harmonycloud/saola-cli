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

package action

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	zeusv1 "github.com/harmonycloud/opensaola/api/v1"
	"github.com/harmonycloud/saola-cli/internal/client"
	"github.com/harmonycloud/saola-cli/internal/config"
	"github.com/harmonycloud/saola-cli/internal/lang"
	"github.com/spf13/cobra"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	sigs "sigs.k8s.io/controller-runtime/pkg/client"
)

// RunOptions holds parameters for "action run".
// RunOptions 保存 "action run" 命令的参数。
type RunOptions struct {
	Config     *config.Config
	Namespace  string
	Middleware string
	Baseline   string
	Params     []string
	Wait       time.Duration
	// Client is injected in tests; nil means use client.New(cfg).
	//
	// Client 在测试中注入；nil 时使用 client.New(cfg) 创建。
	Client sigs.Client
}

// NewCmdRun returns the "action run" command.
//
// 返回 action run 子命令。
func NewCmdRun(cfg *config.Config) *cobra.Command {
	o := &RunOptions{Config: cfg}

	cmd := &cobra.Command{
		Use:   "run",
		Short: lang.T("触发一个 MiddlewareAction", "Trigger a MiddlewareAction"),
		Long: lang.T(
			`创建一个 MiddlewareAction CR，对指定 Middleware 实例触发一次性运维操作。
API Server 以 baseline 名称为前缀生成 Action 名称。`,
			`Create a MiddlewareAction CR to trigger a one-off action against a Middleware instance.
The API server generates an action name with the baseline as its prefix.`,
		),
		Example: `  # 执行备份操作 / Run a backup action
  saola action run --middleware my-redis --baseline redis-backup

  # 带参数执行并等待最多 5 分钟 / Run with extra parameters and wait up to 5 minutes
  saola action run --middleware my-redis --baseline redis-restore --params src=backup-001 --wait 5m`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return o.Run(cmd.Context())
		},
	}

	cmd.Flags().StringVarP(&o.Namespace, "namespace", "n", "", lang.T("目标命名空间（默认使用配置中的命名空间）", "Target namespace (defaults to config namespace)"))
	cmd.Flags().StringVar(&o.Middleware, "middleware", "", lang.T("关联的 Middleware 实例名（必填）", "Name of the Middleware instance to run the action against (required)"))
	cmd.Flags().StringVar(&o.Baseline, "baseline", "", lang.T("MiddlewareActionBaseline 名称（必填）", "Name of the MiddlewareActionBaseline to use (required)"))
	cmd.Flags().StringArrayVar(&o.Params, "params", nil, lang.T("操作参数，可传 JSON 对象或 key=value，可重复使用", "Action parameters as a JSON object or key=value pairs (repeatable)"))
	cmd.Flags().DurationVar(&o.Wait, "wait", 0, lang.T("等待操作完成（如 5m，0 表示不等待）", "Wait for the action to complete (e.g. 5m, 0 = don't wait)"))

	_ = cmd.MarkFlagRequired("middleware")
	_ = cmd.MarkFlagRequired("baseline")

	return cmd
}

// Run executes the action run logic.
// Run 执行 action run 的核心逻辑。
func (o *RunOptions) Run(ctx context.Context) error {
	ns, err := o.Config.ResolveNamespace(o.Namespace, "")
	if err != nil {
		return err
	}

	// Parse params into a JSON map for spec.necessary.
	//
	// 将 --params key=value 解析为 JSON 存入 spec.necessary。
	necessary, err := parseParams(o.Params)
	if err != nil {
		return fmt.Errorf("parse params: %w", err)
	}

	action := &zeusv1.MiddlewareAction{
		ObjectMeta: metav1.ObjectMeta{
			GenerateName: o.Baseline + "-",
			Namespace:    ns,
		},
		Spec: zeusv1.MiddlewareActionSpec{
			MiddlewareName: o.Middleware,
			Baseline:       o.Baseline,
			Necessary:      necessary,
		},
	}

	cli := o.Client
	if cli == nil {
		var err error
		cli, err = client.New(o.Config).Get()
		if err != nil {
			return fmt.Errorf("create k8s client: %w", err)
		}
	}

	middleware := &zeusv1.Middleware{}
	if err = cli.Get(ctx, sigs.ObjectKey{Name: o.Middleware, Namespace: ns}, middleware); err != nil {
		return fmt.Errorf("get Middleware %s/%s: %w", ns, o.Middleware, err)
	}
	labels := make(map[string]string, len(middleware.Labels))
	for key, value := range middleware.Labels {
		labels[key] = value
	}
	action.Labels = labels

	if err = cli.Create(ctx, action); err != nil {
		return fmt.Errorf("create MiddlewareAction: %w", err)
	}
	fmt.Fprintf(os.Stdout, "MiddlewareAction %s/%s created\n", ns, action.Name)

	if o.Wait > 0 {
		fmt.Fprintf(os.Stdout, "Waiting up to %s for action to complete...\n", o.Wait)
		waitCtx, cancel := context.WithTimeout(ctx, o.Wait)
		defer cancel()
		if err = waitForAction(waitCtx, cli, action.Name, ns); err != nil {
			return err
		}
		fmt.Fprintf(os.Stdout, "MiddlewareAction %s completed successfully\n", action.Name)
	}
	return nil
}

// parseParams accepts full JSON objects or the existing comma-separated key=value syntax.
// Scalar key=value inputs stay strings. Nested JSON objects and arrays retain their types.
func parseParams(params []string) (runtime.RawExtension, error) {
	if len(params) == 0 {
		return runtime.RawExtension{}, nil
	}
	values := make(map[string]any)
	for _, param := range params {
		rest := strings.TrimSpace(param)
		if strings.HasPrefix(rest, "{") {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal([]byte(rest), &fields); err != nil {
				return runtime.RawExtension{}, fmt.Errorf("invalid JSON parameters: %w", err)
			}
			for key, field := range fields {
				values[key] = field
			}
			continue
		}
		for rest != "" {
			if strings.HasPrefix(rest, ",") {
				rest = strings.TrimSpace(rest[1:])
				continue
			}
			key, value, found := strings.Cut(rest, "=")
			key = strings.TrimSpace(key)
			if !found || key == "" || strings.Contains(key, ",") {
				return runtime.RawExtension{}, fmt.Errorf("invalid parameter: expected key=value")
			}
			value = strings.TrimSpace(value)
			if strings.HasPrefix(value, "{") || strings.HasPrefix(value, "[") {
				var field json.RawMessage
				decoder := json.NewDecoder(strings.NewReader(value))
				if err := decoder.Decode(&field); err != nil {
					return runtime.RawExtension{}, fmt.Errorf("invalid JSON in parameter %q: %w", key, err)
				}
				values[key] = field
				rest = strings.TrimSpace(value[decoder.InputOffset():])
				if rest != "" && rest[0] != ',' {
					return runtime.RawExtension{}, fmt.Errorf("expected comma after parameter %q", key)
				}
			} else {
				var scalar string
				scalar, rest, _ = strings.Cut(value, ",")
				values[key] = strings.TrimSpace(scalar)
				rest = strings.TrimSpace(rest)
			}
		}
	}
	data, err := json.Marshal(values)
	return runtime.RawExtension{Raw: data}, err
}

// waitForAction polls until the MiddlewareAction reaches a terminal state.
// waitForAction 轮询 MiddlewareAction 直到其进入终态（Available 或失败）。
func waitForAction(ctx context.Context, cli sigs.Client, name, namespace string) error {
	const pollInterval = 2 * time.Second
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out waiting for MiddlewareAction %q: %w", name, ctx.Err())
		case <-time.After(pollInterval):
		}

		action := &zeusv1.MiddlewareAction{}
		if err := cli.Get(ctx, sigs.ObjectKey{Name: name, Namespace: namespace}, action); err != nil {
			return fmt.Errorf("get MiddlewareAction: %w", err)
		}

		switch action.Status.State {
		case zeusv1.StateAvailable:
			return nil
		case zeusv1.StateUnavailable:
			// Unavailable is a terminal failure state for one-shot actions.
			// Unavailable 表示一次性 action 执行失败。
			reason := string(action.Status.Reason)
			if reason == "" {
				reason = "unknown"
			}
			return fmt.Errorf("MiddlewareAction %q failed: %s", name, reason)
		}
	}
}
