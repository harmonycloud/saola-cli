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

package cmdutil

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	zeusv1 "github.com/harmonycloud/opensaola/api/v1"
	"github.com/harmonycloud/saola-cli/internal/lang"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	reviewCondition  = "FieldConflict"
	choiceAnnotation = "middleware.cn/resolve-conflict"
	KeepLive         = "keep-live"
	UseDesired       = "use-desired"
)

// FieldReview contains no business values. New operations remain read-only
// until the CLI understands their consequences.
// 确认信息中没有业务值。CLI 暂不支持的操作仅允许预览。
type FieldReview struct {
	ID            string   `json:"id"`
	APIVersion    string   `json:"apiVersion"`
	Kind          string   `json:"kind"`
	Namespace     string   `json:"namespace,omitempty"`
	Name          string   `json:"name"`
	Configuration string   `json:"configuration,omitempty"`
	Path          string   `json:"path"`
	Location      string   `json:"location,omitempty"`
	Operation     string   `json:"operation"`
	Strategies    []string `json:"strategies"`
}

var reviewID = regexp.MustCompile("^conflict-[0-9a-f]{32}$")

func activeReview(obj metav1.Object, conditions []metav1.Condition) *metav1.Condition {
	c := meta.FindStatusCondition(conditions, reviewCondition)
	if c == nil || c.Status != metav1.ConditionTrue || c.ObservedGeneration != obj.GetGeneration() {
		return nil
	}
	return c
}

func CurrentReview(obj client.Object) (*FieldReview, error) {
	status, err := statusOf(obj)
	if err != nil {
		return nil, err
	}
	c := activeReview(obj, status.conditions)
	if c == nil {
		return nil, nil
	}
	var r FieldReview
	if json.Unmarshal([]byte(c.Message), &r) != nil || !reviewID.MatchString(r.ID) || r.Name == "" || r.Kind == "" || r.Path == "" || r.Operation == "" {
		return nil, errors.New(lang.T("无法识别冲突详情，请检查控制器版本和实例状态", "Cannot read the field review. Check the controller version and instance status"))
	}
	if r.Operation != "Remove" || r.Kind == "Secret" {
		r.Strategies = []string{}
	}
	return &r, nil
}

func ResolveCommand(obj client.Object) string {
	kind := "middleware"
	if _, ok := obj.(*zeusv1.MiddlewareOperator); ok {
		kind = "operator"
	}
	return fmt.Sprintf("saola resolve %s %s -n %s", kind, obj.GetName(), obj.GetNamespace())
}

func HasChoice(obj metav1.Object) bool {
	_, ok := obj.GetAnnotations()[choiceAnnotation]
	return ok
}

// SubmitChoice sends one ID-bound decision. MergeFromWithOptimisticLock
// changes only metadata and rejects a race with any newer object revision.
// 每次确认只针对一个编号。仅修改元数据，若对象已经变化则拒绝提交。
func SubmitChoice(ctx context.Context, cli client.Client, obj client.Object, id, strategy string, timeout time.Duration) error {
	if obj.GetUID() == "" || obj.GetResourceVersion() == "" || obj.GetDeletionTimestamp() != nil {
		return errors.New(lang.T("无法确认实例身份或实例正在删除", "Cannot confirm instance identity or the instance is terminating"))
	}
	r, err := CurrentReview(obj)
	if err != nil {
		return err
	}
	if r == nil || id != r.ID || obj.GetAnnotations()[zeusv1.LabelUpdate] != "" {
		return fmt.Errorf(lang.T("这次确认已失效，请重新查看 %s", "Review expired. Check again with %s"), ResolveCommand(obj))
	}
	if HasChoice(obj) {
		return errors.New(lang.T("已有待处理的选择，请等待控制器确认", "A choice is pending. Wait for the controller"))
	}
	if (strategy != KeepLive && strategy != UseDesired) || !slices.Contains(r.Strategies, strategy) {
		return errors.New(lang.T("本次冲突不支持此操作，请核对并修改实例配置", "This choice is unavailable. Review and edit the instance configuration"))
	}
	before, ok := obj.DeepCopyObject().(client.Object)
	if !ok {
		return fmt.Errorf("unsupported owner %T", obj)
	}
	raw, err := json.Marshal(map[string]string{"id": r.ID, "strategy": strategy})
	if err != nil {
		return err
	}
	annotations := obj.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	annotations[choiceAnnotation] = string(raw)
	obj.SetAnnotations(annotations)
	if err := cli.Patch(ctx, obj, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{})); err != nil {
		return fmt.Errorf(lang.T("提交确认时出错，请重新查看 %s。%w", "Could not submit the decision. Check %s again. %w"), ResolveCommand(obj), err)
	}
	if timeout <= 0 {
		return nil
	}
	return waitForChoice(ctx, cli, before, string(raw), timeout)
}

func waitForChoice(ctx context.Context, cli client.Reader, owner client.Object, request string, timeout time.Duration) error {
	err := wait.PollUntilContextTimeout(ctx, min(time.Second, max(100*time.Millisecond, timeout/5)), timeout, true, func(ctx context.Context) (bool, error) {
		var now client.Object = &zeusv1.Middleware{}
		if _, ok := owner.(*zeusv1.MiddlewareOperator); ok {
			now = &zeusv1.MiddlewareOperator{}
		}
		if err := cli.Get(ctx, client.ObjectKeyFromObject(owner), now); err != nil {
			return false, err
		}
		if now.GetUID() != owner.GetUID() || now.GetGeneration() != owner.GetGeneration() || now.GetDeletionTimestamp() != nil {
			return false, errors.New(lang.T("等待期间实例已变化，请重新检查", "Instance changed while waiting. Review it again"))
		}
		if choice, exists := now.GetAnnotations()[choiceAnnotation]; exists {
			if choice != request {
				return false, errors.New(lang.T("等待期间选择已被替换", "The choice was replaced while waiting"))
			}
			return false, nil
		}
		review, err := CurrentReview(now)
		if err != nil {
			return false, err
		}
		if review != nil {
			return false, fmt.Errorf(lang.T("仍有冲突需要处理，请运行 %s", "A field conflict remains. Run %s"), ResolveCommand(now))
		}
		s, err := statusOf(now)
		if err != nil {
			return false, err
		}
		return s.observed == now.GetGeneration() && s.state == zeusv1.StateAvailable && now.GetAnnotations()[pendingUpgrade] == "" && now.GetAnnotations()[zeusv1.LabelUpdate] == "", nil
	})
	if err != nil {
		return fmt.Errorf(lang.T("选择已提交，尚未确认发布完成。%w", "Decision submitted. Publication is not confirmed. %w"), err)
	}
	return nil
}
