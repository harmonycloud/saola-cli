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

package pkgcmd

import (
	"fmt"

	v1 "github.com/harmonycloud/opensaola/api/v1"
	"github.com/harmonycloud/saola-cli/internal/consts"
	corev1 "k8s.io/api/core/v1"
)

const (
	annotationUninstallError = "middleware.cn/uninstallError"
	finalizerPackageSecret   = "middleware.cn/package-secret-cleanup"
)

func checkPackageSecret(secret *corev1.Secret) error {
	if !consts.IsPackageProject(secret.Labels[v1.LabelProject]) || len(secret.Data[consts.Release]) == 0 {
		return fmt.Errorf("Secret %q belongs to another resource (not an OpenSaola package Secret)", secret.Name)
	}
	return nil
}
