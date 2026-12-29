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
	"strings"
	"testing"
	"time"

	zeusv1 "github.com/harmonycloud/opensaola/api/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

const testReviewID = "conflict-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func reviewObject() *zeusv1.Middleware {
	m := &zeusv1.Middleware{ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "ns", Generation: 3, ResourceVersion: "7", UID: "one", Annotations: map[string]string{"foreign": "keep"}}}
	m.Status.Conditions = []metav1.Condition{{Type: reviewCondition, Status: metav1.ConditionTrue, ObservedGeneration: 3, Message: `{"id":"` + testReviewID + `","kind":"Deployment","name":"demo","operation":"Remove","strategies":["keep-live","use-desired"],"path":".spec.value"}`}}
	return m
}

func TestSubmitChoiceOnlyPatchesTheObservedVersion(t *testing.T) {
	obj := reviewObject()
	scheme := runtime.NewScheme()
	if err := zeusv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	var patches int
	cli := fake.NewClientBuilder().WithScheme(scheme).WithObjects(obj.DeepCopy()).WithInterceptorFuncs(interceptor.Funcs{
		Patch: func(ctx context.Context, cli client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
			data, err := p.Data(obj)
			if err != nil {
				return err
			}
			patches++
			var changes map[string]json.RawMessage
			if err = json.Unmarshal(data, &changes); err != nil {
				return err
			}
			var metadata map[string]json.RawMessage
			if err = json.Unmarshal(changes["metadata"], &metadata); err != nil {
				return err
			}
			var annotations map[string]string
			if err = json.Unmarshal(metadata["annotations"], &annotations); err != nil {
				return err
			}
			if len(changes) != 1 || len(metadata) != 2 || string(metadata["resourceVersion"]) != "\"7\"" || len(annotations) != 1 || !strings.Contains(annotations[choiceAnnotation], testReviewID) {
				t.Fatalf("unexpected patch: %s", data)
			}
			return cli.Patch(ctx, obj, p, opts...)
		},
	}).Build()
	stale := obj.DeepCopy()
	if err := SubmitChoice(t.Context(), cli, obj, testReviewID, KeepLive, 0); err != nil {
		t.Fatal(err)
	}
	if err := SubmitChoice(t.Context(), cli, stale, testReviewID, UseDesired, 0); err == nil {
		t.Fatal("stale revision accepted")
	}
	live := &zeusv1.Middleware{}
	if err := cli.Get(t.Context(), client.ObjectKeyFromObject(obj), live); err != nil {
		t.Fatal(err)
	}
	if patches != 2 || live.Annotations["foreign"] != "keep" || !strings.Contains(live.Annotations[choiceAnnotation], KeepLive) {
		t.Fatalf("wrong annotations %v", live.Annotations)
	}
	if got := UpgradeSummary(live, live.Status.Conditions); got != "Resolving" {
		t.Fatal(got)
	}
}

func TestReviewRefusalsDoNotWrite(t *testing.T) {
	for _, mutate := range []func(*zeusv1.Middleware){
		func(m *zeusv1.Middleware) { m.Generation++ },
		func(m *zeusv1.Middleware) { m.Status.Conditions[0].Status = metav1.ConditionFalse },
		func(m *zeusv1.Middleware) { m.Annotations[choiceAnnotation] = "pending" },
		func(m *zeusv1.Middleware) { m.Annotations[zeusv1.LabelUpdate] = "new" },
		func(m *zeusv1.Middleware) { m.Status.Conditions[0].Message = "invalid" },
		func(m *zeusv1.Middleware) { m.UID = "" },
		func(m *zeusv1.Middleware) {
			m.Status.Conditions[0].Message = strings.ReplaceAll(m.Status.Conditions[0].Message, "Deployment", "Secret")
		},
		func(m *zeusv1.Middleware) {
			m.Status.Conditions[0].Message = strings.ReplaceAll(m.Status.Conditions[0].Message, "Remove", "Replace")
		},
		func(m *zeusv1.Middleware) {
			m.Status.Conditions[0].Message = strings.ReplaceAll(m.Status.Conditions[0].Message, "keep-live", "force")
		},
	} {
		obj := reviewObject()
		mutate(obj)
		if err := SubmitChoice(t.Context(), nil, obj, testReviewID, KeepLive, 0); err == nil {
			t.Fatal("invalid choice accepted")
		}
	}
	obj := reviewObject()
	target := UpgradeTarget{UID: obj.UID}
	if done, err := target.Result(obj, "", zeusv1.StateAvailable, obj.Generation, obj.Status.Conditions, ""); done || err == nil || !strings.Contains(err.Error(), ResolveCommand(obj)) {
		t.Fatalf("unactionable wait: done=%t err=%v", done, err)
	}
	if got := UpgradeSummary(obj, []metav1.Condition{{Type: zeusv1.CondTypeUpdating, ObservedGeneration: 1, Status: metav1.ConditionTrue}}); got != "-" {
		t.Fatal(got)
	}
}

func TestWaitForChoiceRefusesReplacedInstance(t *testing.T) {
	obj := reviewObject()
	scheme := runtime.NewScheme()
	if err := zeusv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	newer := obj.DeepCopy()
	newer.UID = "other"
	newer.Status.Conditions = nil
	newer.Status.State = zeusv1.StateAvailable
	newer.Status.ObservedGeneration = newer.Generation
	cli := fake.NewClientBuilder().WithScheme(scheme).WithObjects(newer).Build()
	if err := waitForChoice(t.Context(), cli, obj, "old", time.Second); err == nil {
		t.Fatal("claimed success on replaced owner")
	}
}
