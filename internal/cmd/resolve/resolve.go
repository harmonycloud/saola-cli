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

package resolve

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	zeusv1 "github.com/harmonycloud/opensaola/api/v1"
	"github.com/harmonycloud/saola-cli/internal/client"
	"github.com/harmonycloud/saola-cli/internal/cmdutil"
	"github.com/harmonycloud/saola-cli/internal/config"
	"github.com/harmonycloud/saola-cli/internal/lang"
	"github.com/spf13/cobra"
	sigs "sigs.k8s.io/controller-runtime/pkg/client"
)

type options struct {
	id, output string
	keep, use  bool
	wait       time.Duration
}

func NewCmdResolve(cfg *config.Config) *cobra.Command {
	root := &cobra.Command{Use: "resolve", Aliases: []string{"conflicts"}, Short: lang.T("查看或处理阻止发布的字段冲突", "Review or resolve a field conflict blocking publication")}
	for _, kind := range []string{"middleware", "operator"} {
		var o options
		cmd := &cobra.Command{Use: kind + " <name>", Short: lang.T("默认只查看冲突，指定确认编号和处理方式后提交", "Preview a conflict or submit a choice for a specific review ID"),
			Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
				if err := o.validate(); err != nil {
					return err
				}
				ns, err := cfg.ResolveNamespace("", "")
				if err != nil {
					return err
				}
				cli, err := client.New(cfg).Get()
				if err != nil {
					return err
				}
				var obj sigs.Object = &zeusv1.Middleware{}
				if kind == "operator" {
					obj = &zeusv1.MiddlewareOperator{}
				}
				if err := cli.Get(cmd.Context(), sigs.ObjectKey{Namespace: ns, Name: args[0]}, obj); err != nil {
					return err
				}
				return o.run(cmd, cli, obj)
			}}
		if kind == "middleware" {
			cmd.Aliases = []string{"mid", "mw"}
		} else {
			cmd.Aliases = []string{"mo", "op", "middlewareoperator"}
		}
		flags := cmd.Flags()
		flags.StringVarP(&o.output, "output", "o", "", lang.T("预览输出格式，支持 json", "Preview format (json)"))
		flags.StringVar(&o.id, "id", "", lang.T("本次预览提供的确认编号", "Review ID shown in the preview"))
		flags.BoolVar(&o.keep, "keep-live", false, lang.T("保留现场字段并继续发布", "Keep the live field and continue publication"))
		flags.BoolVar(&o.use, "use-desired", false, lang.T("按目标配置删除提示的字段并继续发布", "Remove the reported field as requested and continue publication"))
		flags.DurationVar(&o.wait, "wait", 0, lang.T("提交后等待控制器确认发布的时间，如 2m", "Wait for the controller to confirm publication, e.g. 2m"))
		root.AddCommand(cmd)
	}
	return root
}

func (o options) validate() error {
	if o.wait < 0 || (o.wait != 0 && o.id == "") {
		return errors.New(lang.T("--wait 只能在提交选择时指定正的等待时间", "Use --wait with a positive duration when submitting a choice"))
	}
	if o.output != "" && (o.output != "json" || o.id != "") {
		return errors.New(lang.T("仅预览时支持 -o json", "Only -o json is supported, for preview only"))
	}
	if o.keep && o.use || (o.keep || o.use) != (o.id != "") {
		return errors.New(lang.T("请先查看冲突，再指定 --id 并选择 --keep-live 或 --use-desired 中的一项", "Preview the conflict, then specify --id with either --keep-live or --use-desired"))
	}
	return nil
}

func (o options) run(cmd *cobra.Command, cli sigs.Client, obj sigs.Object) error {
	out := cmd.OutOrStdout()
	if o.id == "" {
		r, err := cmdutil.CurrentReview(obj)
		if err != nil {
			return err
		}
		if o.output == "json" {
			return json.NewEncoder(out).Encode(r)
		}
		if r == nil {
			fmt.Fprintln(out, lang.T("当前未报告需要确认的字段冲突。请另行查看发布状态。", "No field conflict is reported for this generation. Check publication status separately."))
			return nil
		}
		preview(out, obj, r)
		return nil
	}
	strategy := cmdutil.KeepLive
	if o.use {
		strategy = cmdutil.UseDesired
	}
	if err := cmdutil.SubmitChoice(cmd.Context(), cli, obj, o.id, strategy, o.wait); err != nil {
		return err
	}
	if o.wait > 0 {
		fmt.Fprintln(out, lang.T("字段冲突已解除，控制器已确认发布完成。", "Field conflict cleared. The controller confirmed publication."))
	} else {
		fmt.Fprintf(out, lang.T("选择已提交，等待控制器确认。可再次运行 %s 查看。\n", "Decision submitted, awaiting the controller. Check again with %s.\n"), cmdutil.ResolveCommand(obj))
	}
	return nil
}

func display(s string) string { return strings.Trim(strconv.Quote(s), "\"") }

func preview(out io.Writer, obj sigs.Object, r *cmdutil.FieldReview) {
	target := r.Name
	if r.Namespace != "" {
		target = r.Namespace + "/" + target
	}
	fmt.Fprintf(out, lang.T("发布已暂停。请核对 %s %s 的现场配置。\n", "Publication is blocked. Review the live configuration of %s %s.\n"), display(r.Kind), display(target))
	if r.Configuration != "" {
		fmt.Fprintf(out, lang.T("来源配置  %s\n", "Configuration  %s\n"), display(r.Configuration))
	}
	location := r.Path
	if r.Location != "" {
		location = r.Location
	}
	fmt.Fprintf(out, lang.T("配置项  %s\n", "Field  %s\n"), display(location))
	if r.Operation == "Remove" {
		fmt.Fprintln(out, lang.T("按目标配置继续发布会删除这一项。当前值未显示。", "Applying the target would remove this field. Its value is hidden."))
	} else {
		fmt.Fprintln(out, lang.T("替换这段配置可能丢失现场改动。", "Replacing this configuration may discard live changes."))
	}
	if cmdutil.HasChoice(obj) {
		fmt.Fprintln(out, lang.T("已有选择等待控制器处理。", "A decision is pending."))
		return
	}
	if len(r.Strategies) == 0 {
		fmt.Fprintln(out, lang.T("无法安全地自动处理。请在实例或来源配置中明确要保留的内容，再重新发布。", "Automatic resolution is unavailable. Declare the fields to retain in the instance or source configuration and retry."))
		return
	}
	prefix := cmdutil.ResolveCommand(obj) + " --id " + r.ID
	if slices.Contains(r.Strategies, cmdutil.KeepLive) {
		fmt.Fprintf(out, lang.T("保留现场配置并继续\n  %s --keep-live\n", "Keep the live field and continue\n  %s --keep-live\n"), prefix)
	}
	if slices.Contains(r.Strategies, cmdutil.UseDesired) {
		fmt.Fprintf(out, lang.T("确认删除并继续\n  %s --use-desired\n", "Confirm removal and continue\n  %s --use-desired\n"), prefix)
	}
}
