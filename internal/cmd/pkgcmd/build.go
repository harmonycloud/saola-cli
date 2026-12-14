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
	"os"
	"path/filepath"

	"github.com/harmonycloud/saola-cli/internal/config"
	"github.com/harmonycloud/saola-cli/internal/lang"
	"github.com/harmonycloud/saola-cli/internal/packager"
	"github.com/spf13/cobra"
)

// BuildOptions holds parameters for "package build".
// BuildOptions 保存 "package build" 命令的参数。
type BuildOptions struct {
	Config *config.Config
	PkgDir string
	Output string
}

// NewCmdBuild returns the "package build" command.
//
// 返回 package build 子命令。
func NewCmdBuild(cfg *config.Config) *cobra.Command {
	o := &BuildOptions{Config: cfg}

	cmd := &cobra.Command{
		Use:   "build <pkg-dir>",
		Short: lang.T("从本地目录构建包归档文件", "Build a package archive from a local directory"),
		Long: lang.T(
			`将本地目录打包为 zstd 压缩的 TAR 文件，不执行安装。
打包时跳过 .pkg 文件和本次指定的输出文件。`,
			`Pack the local directory into a zstd-compressed TAR file without installing it.
The archive excludes .pkg files and the selected output file.`,
		),
		Example: `  saola package build .
  saola package build ./my-redis --output ./dist/redis-v1.pkg`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.PkgDir = args[0]
			return o.Run()
		},
	}

	cmd.Flags().StringVarP(&o.Output, "output", "o", "", lang.T("输出文件路径（默认：当前目录下的 <name>-<version>.pkg）", "Output file path (default: <name>-<version>.pkg in current dir)"))
	return cmd
}

func (o *BuildOptions) Run() error {
	fmt.Fprintf(os.Stdout, "Validating package directory %s ...\n", o.PkgDir)
	if err := validatePackageDir(o.PkgDir); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "Packing directory %s ...\n", o.PkgDir)
	data, meta, err := packager.PackDirForOutput(o.PkgDir, o.Output)
	if err != nil {
		return fmt.Errorf("pack: %w", err)
	}

	outPath := o.Output
	if outPath == "" {
		outPath = fmt.Sprintf("%s-%s.pkg", meta.Name, meta.Version)
	}
	// Ensure the output directory exists.
	if dir := filepath.Dir(outPath); dir != "." {
		if err = os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}
	}

	if err = os.WriteFile(outPath, data, 0o644); err != nil {
		return fmt.Errorf("write output file: %w", err)
	}

	fmt.Fprintf(os.Stdout, "Built %s@%s -> %s (%d bytes)\n", meta.Name, meta.Version, outPath, len(data))
	return nil
}
