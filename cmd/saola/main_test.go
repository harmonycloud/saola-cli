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

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Run the real main so a lost --wait or an incorrect exit code fails CI.
// 运行实际入口，检查等待参数是否生效以及进程退出码。
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "--saola-test-cli" {
		os.Args = os.Args[1:]
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runCLI(t *testing.T, handler http.Handler, wantCode int, args ...string) string {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	config := filepath.Join(t.TempDir(), "config")
	raw := fmt.Sprintf(`{
    "apiVersion": "v1", "kind": "Config",
    "clusters": [{"name": "test", "cluster": {"server": %q}}],
    "contexts": [{"name": "test", "context": {"cluster": "test"}}],
    "current-context": "test"
}`, server.URL)
	if err := os.WriteFile(config, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	flags := []string{"--saola-test-cli", "--kubeconfig", config, "--lang", "en", "--no-color", "-n", "test"}
	cmd := exec.CommandContext(ctx, os.Args[0], append(flags, args...)...)
	cmd.Env = []string{"GORACE=atexit_sleep_ms=0", "HOME=" + t.TempDir()}
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != wantCode {
		t.Fatalf("%v: expected exit %d, got %v\n%s", args, wantCode, err, out)
	}
	return string(out)
}

type instance struct{ verb, kind, resource string }

var instances = []instance{
	{"middleware", "Middleware", "middlewares"},
	{"operator", "MiddlewareOperator", "middlewareoperators"},
}

// Serve discovery and a single namespaced object. No live kubeconfig is used.
// 只提供资源发现和单个实例接口，不访问实际集群。
func (i instance) api(t *testing.T, read func() map[string]any, patch func()) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		const gv = "middleware.cn/v1"
		var result any
		switch r.URL.Path {
		case "/api":
			result = metav1.APIVersions{Versions: []string{"v1"}}
		case "/apis":
			v := metav1.GroupVersionForDiscovery{GroupVersion: gv, Version: "v1"}
			result = metav1.APIGroupList{Groups: []metav1.APIGroup{{Name: "middleware.cn", Versions: []metav1.GroupVersionForDiscovery{v}, PreferredVersion: v}}}
		case "/apis/" + gv:
			result = metav1.APIResourceList{GroupVersion: gv, APIResources: []metav1.APIResource{{Name: i.resource, Kind: i.kind, Namespaced: true}}}
		case "/apis/" + gv + "/namespaces/test/" + i.resource + "/db":
			if r.Method == http.MethodPatch && patch != nil {
				patch()
			} else if r.Method != http.MethodGet {
				t.Errorf("unexpected %s", r.Method)
			}
			result = read()
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(result); err != nil {
			t.Error(err)
		}
	})
}

func (i instance) object(version, condition string, annotations map[string]string) map[string]any {
	status := map[string]any{"state": "Available", "observedGeneration": 1, "runtime": "Ready"}
	if condition != "" {
		c := metav1.Condition{Type: "Updating", Status: metav1.ConditionStatus(condition), ObservedGeneration: 1}
		if condition == "False" {
			c.Reason = "UpdatingFailed"
			c.Message = "target package rejected"
		}
		if condition == "True" {
			c.Reason = "UpdatingSuccess"
		}
		status["conditions"] = []metav1.Condition{c}
	}
	return map[string]any{
		"kind": i.kind, "apiVersion": "middleware.cn/v1",
		"metadata": metav1.ObjectMeta{
			Name: "db", Namespace: "test", UID: "original", Generation: 1, ResourceVersion: "10",
			Annotations: annotations, Labels: map[string]string{"middleware.cn/packageversion": version},
		},
		"spec":   map[string]string{"baseline": "standard"},
		"status": status,
	}
}

func TestUpgradeWaitExit(t *testing.T) {
	for _, i := range instances {
		for _, tc := range []struct {
			name, version, condition, want string
			code                           int
		}{
			{"rejected", "1", "False", "target package rejected", 1},
			{"legacy rejection", "1", "", `expected "2" and "standard"`, 1},
			{"legacy success", "2", "", "upgrade completed", 0},
			{"success", "2", "True", "upgrade completed", 0},
		} {
			t.Run(i.verb+"/"+tc.name, func(t *testing.T) {
				var submitted atomic.Bool
				api := i.api(t, func() map[string]any {
					if !submitted.Load() {
						return i.object("1", "", nil)
					}
					return i.object(tc.version, tc.condition, nil)
				}, func() { submitted.Store(true) })
				out := runCLI(t, api, tc.code, "upgrade", i.verb, "db", "--to-version", "2", "--wait", "5s")
				if tc.code != 0 && strings.Contains(out, "upgrade completed") {
					t.Fatalf("announced success after rejected upgrade: %s", out)
				}
				if !submitted.Load() || !strings.Contains(out, tc.want) {
					t.Fatalf("expected %q after submitting upgrade, got %s", tc.want, out)
				}
			})
		}
	}
}

func TestGetUpgradeColumn(t *testing.T) {
	for _, i := range instances {
		for _, tc := range []struct {
			condition, format, want string
			annotations             map[string]string
		}{
			{"", "table", "-", nil},
			{"False", "table", "Failed", nil},
			{"True", "table", "Succeeded", nil},
			{"True", "wide", "InProgress", map[string]string{"middleware.cn/update": "3"}},
			{"False", "wide", "Retrying", map[string]string{"middleware.cn/pending-upgrade": `{"target":{"version":"2","baseline":"standard"}}`}},
		} {
			t.Run(i.verb+"/"+tc.want, func(t *testing.T) {
				api := i.api(t, func() map[string]any { return i.object("2", tc.condition, tc.annotations) }, nil)
				out := runCLI(t, api, 0, "get", i.verb, "db", "-o", tc.format)
				header, row, ok := strings.Cut(strings.TrimSpace(out), "\n")
				values := strings.Fields(row)
				if ok {
					for col, name := range strings.Fields(header) {
						if name == "UPGRADE" && col < len(values) && values[col] == tc.want {
							return
						}
					}
				}
				t.Fatalf("expected UPGRADE=%s, got\n%s", tc.want, out)
			})
		}
	}
}

// A second invocation must join the pending publication without submitting a patch.
// 再次等待同一目标时，沿用原发布记录，不重复提交。
func TestResumeUpgrade(t *testing.T) {
	for _, i := range instances {
		t.Run(i.verb, func(t *testing.T) {
			var reads atomic.Int32
			api := i.api(t, func() map[string]any {
				if reads.Add(1) <= 2 {
					return i.object("2", "False", map[string]string{"middleware.cn/pending-upgrade": `{"target":{"version":"2","baseline":"standard"}}`})
				}
				return i.object("2", "True", nil)
			}, nil)
			out := runCLI(t, api, 0, "upgrade", i.verb, "db", "--to-version", "2", "--wait", "5s")
			if reads.Load() < 3 || !strings.Contains(out, "upgrade completed") || !strings.Contains(out, "target package rejected") {
				t.Fatalf("expected retry diagnostics and eventual success, got %s", out)
			}
		})
	}
}
func TestResolveFieldConflict(t *testing.T) {
	const id = "conflict-0123456789abcdef0123456789abcdef"
	for _, i := range instances {
		t.Run(i.verb, func(t *testing.T) {
			var submitted atomic.Bool
			api := i.api(t, func() map[string]any {
				if submitted.Load() {
					return i.object("2", "True", nil)
				}
				result := i.object("2", "False", nil)
				result["status"] = map[string]any{"state": "Unavailable", "conditions": []metav1.Condition{{
					Type: "FieldConflict", Status: metav1.ConditionTrue, ObservedGeneration: 1,
					Message: `{"id":"` + id + `","apiVersion":"apps/v1","name":"db","kind":"Deployment","path":".spec.template.metadata.annotations.team","operation":"Remove","strategies":["keep-live","use-desired"]}`,
				}}}
				return result
			}, func() { submitted.Store(true) })
			out := runCLI(t, api, 0, "get", i.verb, "db")
			if !strings.Contains(out, "Conflict") {
				t.Fatal(out)
			}
			out = runCLI(t, api, 0, "resolve", i.verb, "db")
			if !strings.Contains(out, "Confirm removal") || !strings.Contains(out, "--id "+id+" --keep-live") {
				t.Fatal(out)
			}
			out = runCLI(t, api, 0, "resolve", i.verb, "db", "-o", "json")
			var r map[string]any
			if json.Unmarshal([]byte(out), &r) != nil || r["id"] != id {
				t.Fatal(out)
			}
			for _, args := range [][]string{{"--id", "stale", "--keep-live"}, {"--keep-live"}, {"--id", id, "--keep-live", "--use-desired"}, {"--id", id}, {"--wait", "1s"}, {"-o", "json", "--id", id, "--keep-live"}} {
				runCLI(t, api, 1, append([]string{"resolve", i.verb, "db"}, args...)...)
			}
			if submitted.Load() {
				t.Fatal("preview or invalid request changed the resource")
			}
			out = runCLI(t, api, 0, "resolve", i.verb, "db", "--id", id, "--keep-live", "--wait", "2s")
			if !submitted.Load() || !strings.Contains(out, "confirmed publication") {
				t.Fatal(out)
			}
		})
	}
}
