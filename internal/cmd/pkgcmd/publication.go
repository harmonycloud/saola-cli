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
	"context"
	"errors"
	"fmt"
	"time"

	v1 "github.com/harmonycloud/opensaola/api/v1"
	"github.com/harmonycloud/saola-cli/internal/consts"
	"github.com/harmonycloud/saola-cli/internal/k8s"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/util/retry"
	sigs "sigs.k8s.io/controller-runtime/pkg/client"
)

// The operator only watches project=opensaola and project=zeus-operator.
// This marker makes an interrupted CLI publication recognizable and recoverable.
const stagedProject = "saola-cli-staging"

func isStagedPackage(secret *corev1.Secret) bool {
	return secret.Labels[v1.LabelProject] == stagedProject && secret.Labels[v1.LabelPackageName] == secret.Name && secret.Immutable != nil && *secret.Immutable
}

func createPackageVersion(ctx context.Context, cli sigs.Client, desired *corev1.Secret) error {
	// Catch existing identities and missing list permissions before writing anything.
	if err := checkVersionName(ctx, cli, desired); err != nil {
		return err
	}
	staged := desired.DeepCopy()
	staged.Labels[v1.LabelProject] = stagedProject
	delete(staged.Annotations, v1.LabelInstall)
	if err := cli.Create(ctx, staged); err != nil {
		return err
	}
	return publishStagedPackage(ctx, cli, staged)
}

func resumePackageVersion(ctx context.Context, cli sigs.Client, staged, desired *corev1.Secret) error {
	if staged.DeletionTimestamp != nil || staged.Labels[v1.LabelComponent] != desired.Labels[v1.LabelComponent] || staged.Labels[v1.LabelPackageVersion] != desired.Labels[v1.LabelPackageVersion] {
		return fmt.Errorf("Secret %q holds another pending package publication", staged.Name)
	}
	if err := checkPackageContents(staged, desired); err != nil {
		return err
	}
	return publishStagedPackage(ctx, cli, staged)
}

func publishStagedPackage(ctx context.Context, cli sigs.Client, staged *corev1.Secret) error {
	// This second, consistent LIST takes place *after* this candidate becomes
	// visible. Two concurrent names cannot both see their version as unclaimed.
	// A preferred contender waits until its peers have withdrawn. It never
	// publishes while another candidate still exists.
	err := retry.OnError(wait.Backoff{Duration: 30 * time.Millisecond, Factor: 2, Steps: 6}, func(err error) bool { return errors.Is(err, errWaitForContender) }, func() error {
		return checkVersionName(ctx, cli, staged)
	})
	if err != nil {
		opts := sigs.Preconditions{UID: &staged.UID, ResourceVersion: &staged.ResourceVersion}
		if deleteErr := cli.Delete(ctx, staged, opts); deleteErr != nil && !apierrors.IsNotFound(deleteErr) {
			return errors.Join(err, fmt.Errorf("remove unpublished Secret %q: %w", staged.Name, deleteErr))
		}
		return err
	}

	patch := sigs.MergeFromWithOptions(staged.DeepCopy(), sigs.MergeFromWithOptimisticLock{})
	staged.Labels[v1.LabelProject] = consts.ProjectOpenSaola
	if staged.Annotations == nil {
		staged.Annotations = map[string]string{}
	}
	staged.Annotations[v1.LabelInstall] = "true"
	if err := cli.Patch(ctx, staged, patch); err != nil {
		return fmt.Errorf("activate package Secret %q (retry with the same name and contents): %w", staged.Name, err)
	}
	return nil
}

var errWaitForContender = errors.New("waiting for another pending publication")

func checkVersionName(ctx context.Context, cli sigs.Client, desired *corev1.Secret) error {
	component, version := desired.Labels[v1.LabelComponent], desired.Labels[v1.LabelPackageVersion]
	items, err := k8s.GetSecretMetadatas(ctx, cli, desired.Namespace, sigs.MatchingLabels{
		v1.LabelComponent: component, v1.LabelPackageVersion: version,
	})
	if err != nil {
		return fmt.Errorf("check package %s@%s in namespace %q: %w", component, version, desired.Namespace, err)
	}
	var pending string
	for _, item := range items.Items {
		project := item.Labels[v1.LabelProject]
		if item.Name == desired.Name || (!consts.IsPackageProject(project) && project != stagedProject) {
			continue
		}
		if isStagedPackage(desired) && project == stagedProject && desired.Name < item.Name {
			pending = item.Name
			continue
		}
		return fmt.Errorf("package %s@%s already uses or is being published as Secret %q; use that name or publish a different version", component, version, item.Name)
	}
	if pending != "" {
		return fmt.Errorf("%w for %s@%s as %q", errWaitForContender, component, version, pending)
	}
	return nil
}
