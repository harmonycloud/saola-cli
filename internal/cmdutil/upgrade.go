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
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	zeusv1 "github.com/harmonycloud/opensaola/api/v1"
	"github.com/harmonycloud/saola-cli/internal/lang"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// UpgradeTarget records the requested package and the failure evidence present before submission.
// An annotation-only retry can have the same generation as the previous request.
type UpgradeTarget struct {
	UID                types.UID
	Version, Baseline  string
	PreviousReason     string
	PreviousConditions []metav1.Condition
	AlreadyAtTarget    bool
}

// The controller writes this receipt atomically with the new version and baseline.
// 控制器切换版本和基线时，同步写入待发布记录。
const pendingUpgrade = "middleware.cn/pending-upgrade"

type upgradeStatus struct {
	kind, baseline string
	state          zeusv1.State
	observed       int64
	conditions     []metav1.Condition
	reason         string
}

// MID and MO share the same upgrade protocol, with different status types.
// MID 与 MO 的状态类型不同，升级协议相同。
func statusOf(obj client.Object) (upgradeStatus, error) {
	switch v := obj.(type) {
	case *zeusv1.Middleware:
		s := v.Status
		return upgradeStatus{"middleware", v.Spec.Baseline, s.State, s.ObservedGeneration, s.Conditions, s.Reason}, nil
	case *zeusv1.MiddlewareOperator:
		s := v.Status
		return upgradeStatus{"middlewareoperator", v.Spec.Baseline, s.State, s.ObservedGeneration, s.Conditions, s.Reason}, nil
	default:
		return upgradeStatus{}, fmt.Errorf("unsupported upgrade type %T", obj)
	}
}

// RunUpgrade submits only the trigger annotations, or joins an active request.
// 只写入升级触发注解。同一目标已在升级时，接续原请求。
func RunUpgrade(ctx context.Context, cli client.Client, obj client.Object, version, baseline string, timeout time.Duration) error {
	version = strings.TrimSpace(version)
	if version == "" {
		return errors.New("--to-version must not be empty")
	}
	if timeout < 0 {
		return errors.New("--wait must not be negative")
	}
	before, err := statusOf(obj)
	if err != nil {
		return err
	}
	if obj.GetDeletionTimestamp() != nil {
		return fmt.Errorf("%s/%s is being deleted", before.kind, obj.GetName())
	}
	baseline = cmp.Or(baseline, before.baseline)
	if strings.TrimSpace(baseline) == "" {
		return errors.New("baseline is required: specify --baseline or ensure spec.baseline is set")
	}
	target := UpgradeTarget{
		UID: obj.GetUID(), Version: version, Baseline: baseline,
		PreviousReason: before.reason, PreviousConditions: before.conditions,
		AlreadyAtTarget: obj.GetLabels()[zeusv1.LabelPackageVersion] == version && before.baseline == baseline,
	}
	name := before.kind + "/" + obj.GetName()
	resume, err := target.reuseRequest(obj, before)
	if err != nil {
		return err
	}
	if resume {
		// A failure from the active publication should also be visible on a resumed wait.
		// 接续等待时显示当前发布的已有错误，忽略健康实例上保留的历史结果。
		if _, publishing := obj.GetAnnotations()[pendingUpgrade]; publishing || before.state != zeusv1.StateAvailable {
			target.PreviousConditions = nil
			target.PreviousReason = ""
		}
		fmt.Fprintf(os.Stdout, lang.T("%s 正在升级，复用已有请求（版本 %s，基线 %s）\n", "%s upgrade already in progress (version %s, baseline %s), reusing request\n"), name, version, baseline)
	} else {
		original, ok := obj.DeepCopyObject().(client.Object)
		if !ok {
			return fmt.Errorf("cannot copy upgrade object %T", obj)
		}
		annotations := obj.GetAnnotations()
		if annotations == nil {
			annotations = make(map[string]string)
		}
		annotations[zeusv1.LabelUpdate] = version
		annotations[zeusv1.LabelBaseline] = baseline
		obj.SetAnnotations(annotations)
		if err := cli.Patch(ctx, obj, client.MergeFromWithOptions(original, client.MergeFromWithOptimisticLock{})); err != nil {
			return fmt.Errorf("update %s: %w", name, err)
		}
		fmt.Fprintf(os.Stdout, "%s upgrade triggered (-> version %s, baseline %s)\n", name, version, baseline)
	}
	if timeout == 0 {
		return nil
	}
	fmt.Fprintf(os.Stdout, lang.T("等待最多 %s，直到 %s 升级完成...\n", "Waiting up to %s for %s upgrade to complete...\n"), timeout, name)
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := WaitForUpgrade(waitCtx, cli, obj, target); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "%s upgrade completed\n", name)
	return nil
}

// An update annotation is a queued request. A receipt means publication has started.
// update 是待处理的请求，pending-upgrade 表示已切包，正在发布。
func (target UpgradeTarget) reuseRequest(obj client.Object, before upgradeStatus) (bool, error) {
	name := before.kind + "/" + obj.GetName()
	version, baseline := target.Version, target.Baseline
	annotations := obj.GetAnnotations()

	if requested, ok := annotations[zeusv1.LabelUpdate]; ok {
		requestedBaseline := cmp.Or(annotations[zeusv1.LabelBaseline], before.baseline)
		if requested != version || requestedBaseline != baseline {
			return false, fmt.Errorf("upgrade already in progress for %s (version %s, baseline %s)", name, requested, requestedBaseline)
		}
		return true, nil
	}
	if raw, ok := annotations[pendingUpgrade]; ok {
		var receipt struct {
			Target struct{ Version, Baseline string }
		}
		if json.Unmarshal([]byte(raw), &receipt) != nil || receipt.Target.Baseline == "" {
			return false, fmt.Errorf("%s has an invalid %s annotation", name, pendingUpgrade)
		}
		active := cmp.Or(receipt.Target.Version, obj.GetLabels()[zeusv1.LabelPackageVersion])
		if active == version && receipt.Target.Baseline == baseline {
			return true, nil
		}
		fmt.Fprintf(os.Stderr, lang.T("警告：%s 正在发布 %s (%s)，将请求切换到 %s (%s)\n", "Warning: replacing pending upgrade of %s from %s (%s) to %s (%s)\n"), name, active, receipt.Target.Baseline, version, baseline)
	}
	return false, nil
}

// A retained result from a prior attempt is not evidence of this request's failure.
// 普通协调会保留历史结果，仅使用本轮出现的失败信息。
func (target UpgradeTarget) failure(obj metav1.Object, state zeusv1.State, conditions []metav1.Condition, reason string) string {
	current := meta.FindStatusCondition(conditions, zeusv1.CondTypeUpdating)
	if current == nil {
		if state == zeusv1.StateUnavailable && reason != target.PreviousReason {
			return reason
		}
		return ""
	}
	if current.Status != metav1.ConditionFalse || current.ObservedGeneration != obj.GetGeneration() ||
		apiequality.Semantic.DeepEqual(current, meta.FindStatusCondition(target.PreviousConditions, zeusv1.CondTypeUpdating)) {
		return ""
	}
	return cmp.Or(current.Message, reason, current.Reason, "Updating=False")
}

// Result waits for both the package switch and the separate status update.
// 切包和状态写入是两次独立操作，需要等待两者都完成。
func (target UpgradeTarget) Result(obj metav1.Object, baseline string, state zeusv1.State, observed int64, conditions []metav1.Condition, reason string) (bool, error) {
	if target.UID != "" && target.UID != obj.GetUID() {
		return false, fmt.Errorf("object was replaced (UID changed from %s to %s)", target.UID, obj.GetUID())
	}
	if obj.GetDeletionTimestamp() != nil {
		return false, errors.New("object is being deleted")
	}
	if requested, pending := obj.GetAnnotations()[zeusv1.LabelUpdate]; pending {
		requestedBaseline := cmp.Or(obj.GetAnnotations()[zeusv1.LabelBaseline], baseline)
		if requested != target.Version || requestedBaseline != target.Baseline {
			return false, fmt.Errorf("upgrade request was replaced by version %q and baseline %q", requested, requestedBaseline)
		}
		return false, nil
	}
	if owner, ok := obj.(client.Object); ok && activeReview(obj, conditions) != nil && !HasChoice(obj) {
		return false, fmt.Errorf(lang.T("需要确认现场配置，请运行 %s", "A field requires review. Run %s"), ResolveCommand(owner))
	}
	applied := obj.GetLabels()[zeusv1.LabelPackageVersion] == target.Version && baseline == target.Baseline
	if _, pending := obj.GetAnnotations()[pendingUpgrade]; pending {
		return false, nil
	}
	failure := target.failure(obj, state, conditions, reason)
	// After switching, an Unavailable status may still describe the previous rollout.
	// 切包后的第一份不可用状态可能尚未刷新。
	ready := state == zeusv1.StateAvailable && observed == obj.GetGeneration()
	if failure != "" && (!applied || target.AlreadyAtTarget || ready) {
		return false, errors.New(failure)
	}
	if !ready {
		return false, nil
	}
	if !applied {
		return false, fmt.Errorf("upgrade request ended with package version %q and baseline %q; expected %q and %q", obj.GetLabels()[zeusv1.LabelPackageVersion], baseline, target.Version, target.Baseline)
	}
	return true, nil
}

// WaitForUpgrade follows the original object and keeps retryable failures visible.
// 按原对象 UID 等待，发布仍可重试时持续跟踪并提示最近的失败。
func WaitForUpgrade(ctx context.Context, cli client.Reader, obj client.Object, target UpgradeTarget) error {
	key := client.ObjectKeyFromObject(obj)
	before, err := statusOf(obj)
	if err != nil {
		return err
	}
	label := fmt.Sprintf("%s %s to %s (%s)", before.kind, key, target.Version, target.Baseline)
	interval := 2 * time.Second
	if deadline, ok := ctx.Deadline(); ok {
		interval = min(interval, max(100*time.Millisecond, time.Until(deadline)/4))
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var latest, lastRead string
	for {
		var live client.Object = &zeusv1.Middleware{}
		if _, ok := obj.(*zeusv1.MiddlewareOperator); ok {
			live = &zeusv1.MiddlewareOperator{}
		}
		err := cli.Get(ctx, key, live)
		switch {
		case err == nil:
			s, err := statusOf(live)
			if err != nil {
				return err
			}
			done, failure := target.Result(live, s.baseline, s.state, s.observed, s.conditions, s.reason)
			if failure != nil {
				if activeReview(live, s.conditions) != nil {
					return fmt.Errorf("%s: %w", label, failure)
				}
				return fmt.Errorf("%s upgrade failed: %w", label, failure)
			}
			if done {
				return nil
			}
			lastRead = fmt.Sprintf("state=%s, observedGeneration=%d/%d", s.state, s.observed, live.GetGeneration())
			if why := target.failure(live, s.state, s.conditions, s.reason); why != "" && why != latest {
				latest = why
				fmt.Fprintf(os.Stderr, lang.T("%s 升级暂未完成，继续等待：%s\n", "%s upgrade still pending, continuing to wait: %s\n"), label, why)
			}
		case apierrors.IsNotFound(err), apierrors.IsForbidden(err), apierrors.IsUnauthorized(err):
			return fmt.Errorf("poll %s: %w", label, err)
		case ctx.Err() == nil:
			lastRead = err.Error()
		}
		select {
		case <-ctx.Done():
			if latest != "" {
				lastRead += "; last upgrade error: " + latest
			}
			return fmt.Errorf("waiting for %s: %w (%s)", label, ctx.Err(), lastRead)
		case <-ticker.C:
		}
	}
}

// UpgradeSummary shows publication progress separately from workload readiness.
// 发布进度与工作负载就绪状态分开展示，新的请求优先于保留的历史结果。
func UpgradeSummary(obj metav1.Object, conditions []metav1.Condition) string {
	if _, requested := obj.GetAnnotations()[zeusv1.LabelUpdate]; requested {
		return "InProgress"
	}
	if activeReview(obj, conditions) != nil {
		if HasChoice(obj) {
			return "Resolving"
		}
		return "Conflict"
	}
	c := meta.FindStatusCondition(conditions, zeusv1.CondTypeUpdating)
	if _, pending := obj.GetAnnotations()[pendingUpgrade]; pending {
		if c != nil && c.ObservedGeneration == obj.GetGeneration() && c.Status == metav1.ConditionFalse {
			return "Retrying"
		}
		return "InProgress"
	}
	if c == nil || (c.ObservedGeneration > 0 && c.ObservedGeneration != obj.GetGeneration()) {
		return "-"
	}
	switch c.Status {
	case metav1.ConditionTrue:
		return "Succeeded"
	case metav1.ConditionFalse:
		return "Failed"
	default:
		return "InProgress"
	}
}
