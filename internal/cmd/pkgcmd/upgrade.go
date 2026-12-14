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
	"bytes"
	"context"
	"fmt"
	"maps"
	"os"
	"time"

	v1 "github.com/harmonycloud/opensaola/api/v1"
	"github.com/harmonycloud/saola-cli/internal/client"
	"github.com/harmonycloud/saola-cli/internal/config"
	"github.com/harmonycloud/saola-cli/internal/consts"
	"github.com/harmonycloud/saola-cli/internal/lang"
	"github.com/harmonycloud/saola-cli/internal/packager"
	"github.com/harmonycloud/saola-cli/internal/packages"
	"github.com/harmonycloud/saola-cli/internal/waiter"
	"github.com/spf13/cobra"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/util/retry"
	sigs "sigs.k8s.io/controller-runtime/pkg/client"
)

// UpgradeOptions holds parameters for "package upgrade".
//
// UpgradeOptions 保存 "package upgrade" 命令的参数。
type UpgradeOptions struct {
	Config *config.Config
	PkgDir string
	Name   string
	Wait   time.Duration
	// Client is the k8s client to use. If nil, a real client is built from Config.
	//
	// Client 为注入的 k8s 客户端；为 nil 时从 Config 构建真实客户端（供测试注入 fake client）。
	Client sigs.Client
}

// NewCmdUpgrade returns the "package upgrade" command.
//
// 返回 "package upgrade" 命令。
func NewCmdUpgrade(cfg *config.Config) *cobra.Command {
	o := &UpgradeOptions{Config: cfg}

	cmd := &cobra.Command{
		Use:   "upgrade <pkg-dir>",
		Short: lang.T("升级已有的中间件包", "Upgrade an existing middleware package"),
		Long: lang.T(
			`按包版本创建 Secret，由 Operator 切换已启用的包。同名同内容会复用已有包。
内容变化时，请更新 metadata.yaml 的 version 并使用新的 Secret 名称。`,
			`Create a versioned package Secret and let the operator activate it. Repeated upgrades reuse identical package contents.
For changed contents, bump version in metadata.yaml and use a new Secret name.`,
		),
		Example: `  saola package upgrade ./my-redis
  saola package upgrade ./my-redis --name redis-custom
  saola package upgrade ./my-redis --wait 5m`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.PkgDir = args[0]
			return o.Run(cmd.Context())
		},
	}

	cmd.Flags().StringVar(&o.Name, "name", "", lang.T("覆盖 Secret 名称（默认：<name>-<version>）", "Override the Secret name (default: <name>-<version>)"))
	cmd.Flags().DurationVar(&o.Wait, "wait", 0, lang.T("升级后等待安装完成的超时时间（如 5m，0 表示不等待）", "Wait for installation to complete after upgrade (e.g. 5m, 0 = don't wait)"))
	return cmd
}

// Run requests activation of the target package version and optionally waits for it.
func (o *UpgradeOptions) Run(ctx context.Context) error {
	fmt.Fprintf(os.Stdout, "Validating package directory %s ...\n", o.PkgDir)
	if err := validatePackageDir(o.PkgDir); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "Packing directory %s ...\n", o.PkgDir)
	data, meta, err := packager.PackDir(o.PkgDir)
	if err != nil {
		return fmt.Errorf("pack: %w", err)
	}

	secret := packager.BuildInstallSecret(o.Name, o.Config.PkgNamespace, meta, data)

	cli := o.Client
	if cli == nil {
		cli, err = client.New(o.Config).Get()
		if err != nil {
			return fmt.Errorf("create k8s client: %w", err)
		}
	}

	// Re-read state when another upgrade creates or updates the same target first.
	err = retry.OnError(retry.DefaultBackoff, func(err error) bool {
		return apierrors.IsAlreadyExists(err) || apierrors.IsConflict(err)
	}, func() error {
		existing := &corev1.Secret{}
		err := cli.Get(ctx, sigs.ObjectKeyFromObject(secret), existing)
		if apierrors.IsNotFound(err) {
			return createPackageVersion(ctx, cli, secret)
		}
		if err != nil {
			return err
		}
		if isStagedPackage(existing) {
			return resumePackageVersion(ctx, cli, existing, secret)
		}
		return reusePackageSecret(ctx, cli, existing, secret)
	})
	if err != nil {
		return fmt.Errorf("upgrade package %s/%s: %w", secret.Namespace, secret.Name, err)
	}
	fmt.Fprintf(os.Stdout, "Package %s@%s uses Secret %s/%s\n", meta.Name, meta.Version, secret.Namespace, secret.Name)

	// Optionally wait for the operator to complete installation.
	//
	// 可选：等待 operator 完成安装。
	if o.Wait > 0 {
		fmt.Fprintf(os.Stdout, "Waiting up to %s for installation to complete...\n", o.Wait)
		waitCtx, cancel := context.WithTimeout(ctx, o.Wait)
		defer cancel()
		if err = waiter.WaitForInstall(waitCtx, cli, secret.Name, secret.Namespace); err != nil {
			return err
		}
		fmt.Fprintf(os.Stdout, "Package %s installed successfully\n", secret.Name)
	}
	return nil
}

func reusePackageSecret(ctx context.Context, cli sigs.Client, existing, desired *corev1.Secret) error {
	if err := checkPackageSecret(existing); err != nil {
		return err
	}
	if existing.DeletionTimestamp != nil {
		return fmt.Errorf("Secret %q is being deleted", existing.Name)
	}
	if _, uninstall := existing.Annotations[v1.LabelUnInstall]; uninstall {
		return fmt.Errorf("package %q has a pending uninstall", existing.Name)
	}
	for _, label := range []string{v1.LabelComponent, v1.LabelPackageVersion, v1.LabelPackageName} {
		if value := existing.Labels[label]; value != "" && value != desired.Labels[label] {
			return fmt.Errorf("Secret %q belongs to a different package (%s=%q); use the default versioned name or an unused --name", existing.Name, label, value)
		}
	}
	if msg := existing.Annotations[v1.AnnotationInstallError]; msg != "" {
		return fmt.Errorf("operator reported an installation failure: %s; publish corrected contents with a new metadata.yaml version and Secret name", msg)
	}

	if err := checkPackageContents(existing, desired); err != nil {
		return err
	}

	_, installing := existing.Annotations[v1.LabelInstall]
	if installing || existing.Labels[v1.LabelEnabled] == "true" {
		return nil
	}
	if err := checkVersionName(ctx, cli, desired); err != nil {
		return err
	}
	patch := sigs.MergeFromWithOptions(existing.DeepCopy(), sigs.MergeFromWithOptimisticLock{})
	if existing.Annotations == nil {
		existing.Annotations = make(map[string]string)
	}
	existing.Annotations[v1.LabelInstall] = "true"
	return cli.Patch(ctx, existing, patch)
}

func checkPackageContents(existing, desired *corev1.Secret) error {
	release, newRelease := existing.Data[consts.Release], desired.Data[consts.Release]
	if !bytes.Equal(release, newRelease) {
		// A checkout, repack, or a different compressor can change the archive
		// bytes. Compare the same file paths and contents the operator reads.
		oldFiles, err := packages.ReadArchiveFiles(release)
		if err != nil {
			return fmt.Errorf("read existing package contents: %w", err)
		}
		newFiles, err := packages.ReadArchiveFiles(newRelease)
		if err != nil {
			return fmt.Errorf("read local package contents: %w", err)
		}
		if !maps.EqualFunc(oldFiles, newFiles, bytes.Equal) {
			return fmt.Errorf("Secret %q already contains different package contents; bump version in metadata.yaml and use the default versioned name or a new --name", existing.Name)
		}
	}
	return nil
}
