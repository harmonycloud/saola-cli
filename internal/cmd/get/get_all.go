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

package get

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/harmonycloud/saola-cli/internal/client"
	"github.com/harmonycloud/saola-cli/internal/cmd/action"
	"github.com/harmonycloud/saola-cli/internal/cmd/middleware"
	"github.com/harmonycloud/saola-cli/internal/cmd/operator"
	"github.com/harmonycloud/saola-cli/internal/config"
	"github.com/harmonycloud/saola-cli/internal/k8s"
	"github.com/harmonycloud/saola-cli/internal/lang"
	"github.com/harmonycloud/saola-cli/internal/printer"
	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	sigs "sigs.k8s.io/controller-runtime/pkg/client"
)

// newGetAll returns the "get all" sub-command that aggregates middleware, operator, and action.
//
// newGetAll 返回 "get all" 子命令，聚合输出 middleware、operator 和 action 资源。
func newGetAll(cfg *config.Config) *cobra.Command {
	var (
		namespace     string
		allNamespaces bool
		output        string
	)

	cmd := &cobra.Command{
		Use:   "all",
		Short: lang.T("聚合列出 middleware、operator 和 action 资源", "List middleware, operator, and action resources together"),
		Long: lang.T(
			`依次列出集群中的 Middleware、MiddlewareOperator 和 MiddlewareAction 资源。
表格按资源类型分段。JSON/YAML 输出单个 Kubernetes List。`,
			`List Middleware, MiddlewareOperator, and MiddlewareAction resources in sequence.
Tables are grouped by resource type. JSON/YAML output is a single Kubernetes List.`,
		),
		Example: `  saola get all
  saola get all -n my-ns
  saola get all -A
  saola get all -o yaml`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			p, err := printer.New(output)
			if err != nil {
				return err
			}
			ns := ""
			if !allNamespaces {
				ns, err = cfg.ResolveNamespace(namespace, "")
				if err != nil {
					return err
				}
			}
			cli, err := client.New(cfg).Get()
			if err != nil {
				return err
			}
			if printer.IsStructured(output) {
				return printManifestList(ctx, cli, p, cmd.OutOrStdout(), ns)
			}

			mw := &middleware.GetOptions{Config: cfg, Client: cli, Namespace: ns, AllNamespaces: allNamespaces, Output: output}
			op := &operator.GetOptions{Config: cfg, Client: cli, Namespace: ns, AllNamespaces: allNamespaces, Output: output}
			act := &action.GetOptions{Config: cfg, Client: cli, Namespace: ns, AllNamespaces: allNamespaces, Output: output}
			var errs []error
			for i, section := range []struct {
				title string
				run   func(context.Context) error
			}{
				{"Middlewares", mw.Run}, {"Operators", op.Run}, {"Actions", act.Run},
			} {
				if output != "name" {
					if i > 0 {
						fmt.Fprintln(cmd.OutOrStdout())
					}
					fmt.Fprintf(cmd.OutOrStdout(), "=== %s ===\n", section.title)
				}
				if err := section.run(ctx); err != nil {
					errs = append(errs, err)
				}
			}
			return errors.Join(errs...)
		},
	}

	cmd.Flags().StringVarP(&namespace, "namespace", "n", "", lang.T("目标命名空间", "Target namespace"))
	cmd.Flags().BoolVarP(&allNamespaces, "all-namespaces", "A", false, lang.T("跨所有命名空间列出", "List across all namespaces"))
	cmd.Flags().StringVarP(&output, "output", "o", "table", lang.T("输出格式：table|yaml|json|wide|name", "Output format: table|yaml|json|wide|name"))

	return cmd
}

func printManifestList(ctx context.Context, cli sigs.Reader, p printer.Printer, out io.Writer, ns string) error {
	result := &unstructured.UnstructuredList{}
	result.SetAPIVersion("v1")
	result.SetKind("List")
	for _, kind := range []string{"Middleware", "MiddlewareOperator", "MiddlewareAction"} {
		list, err := k8s.ListManifests(ctx, cli, kind, ns)
		if err != nil {
			return err
		}
		result.Items = append(result.Items, list.Items...)
	}
	return p.Print(out, result.UnstructuredContent())
}
