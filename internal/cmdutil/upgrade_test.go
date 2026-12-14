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
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	zeusv1 "github.com/harmonycloud/opensaola/api/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func TestUpgradeResult(t *testing.T) {
	const gen int64 = 3
	prior := metav1.Condition{Type: zeusv1.CondTypeUpdating, ObservedGeneration: gen, Status: metav1.ConditionFalse, Message: "failed last time", LastTransitionTime: metav1.NewTime(time.Unix(100, 0))}
	current := prior
	current.Message = "current package failed"
	stale := current
	stale.ObservedGeneration = gen - 1
	for _, tc := range []struct {
		name, version, reason                  string
		state                                  zeusv1.State
		observed                               int64
		condition                              *metav1.Condition
		pending, alreadyAtTarget, done, failed bool
	}{
		{name: "pending even with failure", version: "1", state: zeusv1.StateUnavailable, condition: &current, pending: true},
		{name: "previous attempt failure", version: "1", state: zeusv1.StateUnavailable, condition: &prior},
		{name: "previous reason only", version: "1", state: zeusv1.StateUnavailable, reason: prior.Message},
		{name: "stale generation", version: "1", state: zeusv1.StateUnavailable, condition: &stale},
		{name: "applied before readiness", version: "2", state: zeusv1.StateUnavailable, reason: "not ready"},
		{name: "applied before status refresh", version: "2", state: zeusv1.StateUnavailable, condition: &current},
		{name: "request consumed without switching version", version: "1", state: zeusv1.StateAvailable, observed: gen, failed: true},
		{name: "available but old generation", version: "2", state: zeusv1.StateAvailable, observed: gen - 1},
		{name: "retained failure on healthy target", version: "2", state: zeusv1.StateAvailable, observed: gen, condition: &prior, done: true},
		{name: "informational reason on legacy target", version: "2", state: zeusv1.StateAvailable, observed: gen, reason: "Ready", done: true},
		{name: "fresh failure before restoring old status", version: "1", state: zeusv1.StateUpdating, observed: gen, condition: &current, failed: true},
		{name: "fresh failure on healthy target", version: "2", state: zeusv1.StateAvailable, observed: gen, condition: &current, failed: true},
		{name: "ready", version: "2", state: zeusv1.StateAvailable, observed: gen, done: true},
		{name: "fresh failure", version: "1", state: zeusv1.StateUnavailable, condition: &current, failed: true},
		{name: "same version failed again", version: "2", state: zeusv1.StateUnavailable, condition: &current, alreadyAtTarget: true, failed: true},
		{name: "failure after condition cleanup", version: "1", state: zeusv1.StateUnavailable, reason: "new package install failure", failed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := UpgradeTarget{Version: "2", Baseline: "redis", PreviousReason: prior.Message, PreviousConditions: []metav1.Condition{prior}, AlreadyAtTarget: tc.alreadyAtTarget}
			obj := &metav1.ObjectMeta{Generation: gen, Labels: map[string]string{zeusv1.LabelPackageVersion: tc.version}}
			if tc.pending {
				obj.Annotations = map[string]string{zeusv1.LabelUpdate: "2"}
			}
			var conditions []metav1.Condition
			if tc.condition != nil {
				conditions = []metav1.Condition{*tc.condition}
			}
			done, err := target.Result(obj, "redis", tc.state, tc.observed, conditions, tc.reason)
			if done != tc.done || (err != nil) != tc.failed {
				t.Fatalf("done=%t, failure=%v", done, err)
			}
		})
	}
}

const publication = `{"id":"one","target":{"version":"2","baseline":"redis"}}`

func TestUpgradeRequestReuse(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := zeusv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, version string
		annotations   map[string]string
		wantError     string
		patches       int
	}{
		{"blank", " \t", nil, "--to-version", 0},
		{"same queued request", "2", map[string]string{zeusv1.LabelUpdate: "2"}, "", 0},
		{"different queued baseline", "2", map[string]string{zeusv1.LabelUpdate: "2", zeusv1.LabelBaseline: "other"}, "already in progress", 0},
		{"same publication", "2", map[string]string{pendingUpgrade: publication}, "", 0},
		{"malformed receipt", "2", map[string]string{pendingUpgrade: "{"}, "invalid", 0},
		{"different publication", "3", map[string]string{pendingUpgrade: publication}, "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obj := &zeusv1.Middleware{ObjectMeta: metav1.ObjectMeta{Name: "example", Namespace: "test", Annotations: tc.annotations, ResourceVersion: "7"}}
			obj.Spec.Baseline = "redis"
			count := 0
			cli := fake.NewClientBuilder().WithScheme(scheme).WithInterceptorFuncs(interceptor.Funcs{
				Patch: func(_ context.Context, _ client.WithWatch, o client.Object, _ client.Patch, _ ...client.PatchOption) error {
					count++
					if o.GetAnnotations()[zeusv1.LabelUpdate] != tc.version || o.GetAnnotations()[pendingUpgrade] != publication {
						t.Fatalf("unexpected annotations %v", o.GetAnnotations())
					}
					return nil
				},
			}).Build()
			err := RunUpgrade(t.Context(), cli, obj, tc.version, "", 0)
			if count != tc.patches || (err == nil) != (tc.wantError == "") || err != nil && !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("patches=%d error=%v", count, err)
			}
		})
	}
}

func TestUpgradeFollowsOriginalObject(t *testing.T) {
	failure := metav1.Condition{Type: zeusv1.CondTypeUpdating, Status: metav1.ConditionFalse, ObservedGeneration: 1, Message: "target package install failed: baseline conflict"}
	for _, tc := range []struct {
		name, uid, version string
		annotations        map[string]string
		want               string
	}{
		{"recreated", "different", "2", nil, "UID changed"},
		{"rejected", "original", "1", nil, "baseline conflict"},
		{"superseded", "original", "2", map[string]string{zeusv1.LabelUpdate: "3"}, "replaced"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obj := &zeusv1.Middleware{}
			obj.Generation = 1
			obj.UID = types.UID(tc.uid)
			obj.Labels = map[string]string{zeusv1.LabelPackageVersion: tc.version}
			obj.Annotations = tc.annotations
			target := UpgradeTarget{UID: "original", Version: "2", Baseline: "redis"}
			done, err := target.Result(obj, "redis", zeusv1.StateAvailable, 1, []metav1.Condition{failure}, "")
			if done || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("done=%v error=%v", done, err)
			}
		})
	}
}

func TestWaitForPublication(t *testing.T) {
	for _, recoverable := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			scheme := runtime.NewScheme()
			if err := zeusv1.AddToScheme(scheme); err != nil {
				t.Fatal(err)
			}
			obj := &zeusv1.MiddlewareOperator{ObjectMeta: metav1.ObjectMeta{Name: "op", Namespace: "demo", Generation: 1, UID: "uid",
				Annotations: map[string]string{pendingUpgrade: publication}, Labels: map[string]string{zeusv1.LabelPackageVersion: "2"}}}
			obj.Spec.Baseline = "redis"
			obj.Status.ObservedGeneration = 1
			obj.Status.State = zeusv1.StateUnavailable
			obj.Status.Conditions = []metav1.Condition{{Type: zeusv1.CondTypeUpdating, Status: metav1.ConditionFalse, ObservedGeneration: 1, Message: "deployment denied"}}
			count := 0
			cli := fake.NewClientBuilder().WithScheme(scheme).WithInterceptorFuncs(interceptor.Funcs{
				Get: func(_ context.Context, _ client.WithWatch, _ client.ObjectKey, o client.Object, _ ...client.GetOption) error {
					count++
					live, ok := o.(*zeusv1.MiddlewareOperator)
					if !ok {
						t.Fatalf("unexpected object %T", o)
					}
					obj.DeepCopyInto(live)
					if count > 1 {
						live.Status.Conditions[0].Status = metav1.ConditionTrue
						live.Status.State = zeusv1.StateAvailable
					}
					if recoverable && count >= 3 {
						delete(live.Annotations, pendingUpgrade)
					}
					return nil
				},
			}).Build()
			err := RunUpgrade(t.Context(), cli, obj, "2", "", 8*time.Second)
			if recoverable {
				if err != nil || count != 3 {
					t.Fatalf("expected success only after receipt removal: polls=%d err=%v", count, err)
				}
			} else if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "deployment denied") {
				t.Fatalf("expected timeout with latest error, got %v", err)
			}
		})
	}
}

func TestUpgradeSummary(t *testing.T) {
	obj := &metav1.ObjectMeta{}
	if got := UpgradeSummary(obj, nil); got != "-" {
		t.Fatalf("no history: %s", got)
	}
	for _, tc := range []struct {
		condition        metav1.ConditionStatus
		annotation, want string
	}{
		{metav1.ConditionUnknown, "", "InProgress"},
		{metav1.ConditionTrue, "", "Succeeded"},
		{metav1.ConditionFalse, "", "Failed"},
		{metav1.ConditionTrue, zeusv1.LabelUpdate, "InProgress"},
		{metav1.ConditionTrue, pendingUpgrade, "InProgress"},
		{metav1.ConditionFalse, pendingUpgrade, "Retrying"},
	} {
		obj.Annotations = map[string]string{tc.annotation: "value"}
		if got := UpgradeSummary(obj, []metav1.Condition{{Type: zeusv1.CondTypeUpdating, Status: tc.condition}}); got != tc.want {
			t.Fatalf("%v: %s", tc, got)
		}
	}
}
