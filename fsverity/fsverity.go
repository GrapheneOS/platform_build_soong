// Copyright (C) 2024 The Android Open Source Project
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package fsverity

import (
	"path/filepath"

	"android/soong/android"

	"github.com/google/blueprint"
	"github.com/google/blueprint/proptools"
)

var pctx = android.NewPackageContext("android/soong/fsverity")

func init() {
	pctx.Import("android/soong/android")
	pctx.HostBinToolVariable("fsverity_metadata_generator", "fsverity_metadata_generator")
	pctx.HostBinToolVariable("fsverity_manifest_generator", "fsverity_manifest_generator")
	pctx.HostBinToolVariable("fsverity", "fsverity")
}

var (
	buildFsverityMeta = pctx.AndroidStaticRule("build_fsverity_meta", blueprint.RuleParams{
		Command:         `$fsverity_metadata_generator --fsverity-path $fsverity --signature none --hash-alg sha256 --output $out $in`,
		CommandDeps:     []string{"$fsverity_metadata_generator", "$fsverity"},
		SandboxDisabled: true,
	})
	buildFsverityManifest = pctx.AndroidStaticRule("build_fsverity_manifest", blueprint.RuleParams{
		Command:         `$fsverity_manifest_generator --fsverity-path $fsverity --output $out @$in`,
		CommandDeps:     []string{"$fsverity_manifest_generator", "$fsverity"},
		SandboxDisabled: true,
	})
)

func BuildManifest(ctx android.ModuleContext, outputPath android.WritablePath, input android.Path, implicits android.Paths) {
	ctx.Build(pctx, android.BuildParams{
		Rule:      buildFsverityManifest,
		Input:     input,
		Implicits: implicits,
		Output:    outputPath,
	})
}

type FsverityProperties struct {
	// Patterns of files for fsverity metadata generation.  For each matched file, a .fsv_meta file
	// will be generated and included to the filesystem image.
	// etc/security/fsverity/BuildManifest.apk will also be generated which contains information
	// about generated .fsv_meta files.
	Inputs proptools.Configurable[[]string]

	// APK libraries to link against, for etc/security/fsverity/BuildManifest.apk
	Libs proptools.Configurable[[]string] `android:"path"`
}

func (p *FsverityProperties) FsverityEnabled(ctx android.ModuleContext) bool {
	return len(p.Inputs.GetOrDefault(ctx, nil)) > 0
}

type FsverityInput struct {
	SrcPath          android.Path
	SymlinkTarget    string
	RelPathInPackage string
}

// Mapping of a given fsverity file, which may be a real file or a symlink, and the on-device
// path it should have relative to the filesystem root.
type FsveritySrcDest struct {
	Src  android.Path
	Dest string
}

func BuildFsverityMetadataFiles(
	ctx android.ModuleContext,
	builder *android.RuleBuilder,
	inputs []FsverityInput,
	outDir android.OutputPath,
	props FsverityProperties,
) (destFiles android.Paths, fileSpecs []FsveritySrcDest) {
	match := func(path string) bool {
		inputs := props.Inputs.GetOrDefault(ctx, nil)
		for _, pattern := range inputs {
			if matched, err := filepath.Match(pattern, path); matched {
				return true
			} else if err != nil {
				ctx.PropertyErrorf("fsverity.inputs", "bad pattern %q", pattern)
				return false
			}
		}
		return false
	}

	// generate .fsv_meta
	for _, input := range inputs {
		if !match(input.RelPathInPackage) {
			continue
		}

		rel := input.RelPathInPackage + ".fsv_meta"
		outPath := android.PathForModuleOut(ctx, "fsverity/meta_files", rel)
		var destPath android.OutputPath
		destPath = outDir.Join(ctx, rel)

		if input.SrcPath != nil {
			// srcPath is copied by CopySpecsToDir()
			ctx.Build(pctx, android.BuildParams{
				Rule:   buildFsverityMeta,
				Input:  input.SrcPath,
				Output: outPath,
			})
			if builder != nil && destPath.String() != "" {
				builder.Command().Text("mkdir -p").Text(filepath.Dir(destPath.String()))
				builder.Command().Textf("cp").Input(outPath).Output(destPath)
				destFiles = append(destFiles, destPath)
			} else {
				destFiles = append(destFiles, outPath)
			}
			fileSpecs = append(fileSpecs, FsveritySrcDest{
				Src:  input.SrcPath,
				Dest: input.RelPathInPackage,
			})
		} else if input.SymlinkTarget != "" {
			target := input.SymlinkTarget + ".fsv_meta"
			ctx.Build(pctx, android.BuildParams{
				Rule:   android.Symlink,
				Output: outPath,
				Args: map[string]string{
					"fromPath": target,
				},
			})
			if builder != nil && destPath.String() != "" {
				builder.Command().Text("mkdir -p").Text(filepath.Dir(destPath.String()))
				builder.Command().
					Textf("cp").
					Flag(ctx.Config().CpPreserveSymlinksFlags()).
					Input(outPath).
					Output(destPath)
			}
			destFiles = append(destFiles, destPath)
			// The fsverity manifest tool needs to actually look at the symlink. But symlink
			// packagingSpecs are not actually created on disk, at least until the staging dir is
			// built for the partition. Create a fake one now so the tool can see it.
			realizedSymlink := android.PathForModuleOut(ctx, "fsverity/realized_symlinks", input.RelPathInPackage)
			ctx.Build(pctx, android.BuildParams{
				Rule:   android.Symlink,
				Output: realizedSymlink,
				Args: map[string]string{
					"fromPath": input.SymlinkTarget,
				},
			})
			fileSpecs = append(fileSpecs, FsveritySrcDest{
				Src:  realizedSymlink,
				Dest: input.RelPathInPackage,
			})
		} else {
			ctx.ModuleErrorf("Expected a file or symlink for fsverity input")
		}
	}
	return destFiles, fileSpecs
}
