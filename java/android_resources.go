// Copyright 2018 Google Inc. All rights reserved.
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

package java

import (
	"path/filepath"
	"strings"

	"android/soong/android"
)

//go:generate go run ../../blueprint/gobtools/codegen

var androidResourceIgnoreFilenames = []string{
	".svn",
	".git",
	".ds_store",
	"*.scc",
	".*",
	"CVS",
	"thumbs.db",
	"picasa.ini",
	"*~",
}

// androidResourceGlob returns the list of files in the given directory, using the standard
// exclusion patterns for Android resources, automatically traversing symbolic links safely.
func androidResourceGlob(ctx android.EarlyModuleContext, dir android.Path) android.Paths {
	return androidResourceGlobInternal(ctx, dir, make(map[string]bool))
}

func isPathEnclosed(ctx android.EarlyModuleContext, path string) bool {
	rel, err := filepath.Rel(ctx.ModuleDir(), path)
	return err == nil && !strings.HasPrefix(rel, "..")
}

// Directory symlinks inside resource folders are resolved programmatically at the
// Soong layer rather than using the core Blueprint globbing engine.
//
// This is done to bridge a critical dilemma:
//  1. AAPT2 infers configuration qualifiers (e.g. locale and carrier codes) strictly from
//     the parent directory names. Thus, Soong MUST feed AAPT2 the virtual paths matching the
//     symlinks (e.g. "res/values-pt-rBR/strings.xml") to build correct localized packages.
//  2. Under hermetic sandboxed builds (nsjail/Siso), virtual symlink paths will dangle and
//     crash the compile command if the target physical files are not explicitly mounted.
//
// By calling ctx.AddNinjaFileDeps on the resolved physical target files, we ensure Siso/Ninja
// monitors them for incremental changes and mounts them safely inside the sandbox container
// while allowing AAPT2 to continue compiling with correct virtual path qualifiers.
func androidResourceGlobInternal(ctx android.EarlyModuleContext, dir android.Path, visited map[string]bool) android.Paths {
	rawFiles := ctx.GlobFiles(filepath.Join(dir.String(), "**/*"), androidResourceIgnoreFilenames)
	files := make(android.Paths, 0, len(rawFiles))
	for _, f := range rawFiles {
		if ctx.IsSymlink(f) {
			linkTarget := ctx.Readlink(f)
			resolvedPath := filepath.Join(filepath.Dir(f.String()), linkTarget)
			targetPath := android.PathForSource(ctx, resolvedPath)

			// Enforce Enclosure (no bypassing visibility checks)
			if !isPathEnclosed(ctx, targetPath.String()) {
				ctx.ModuleErrorf("symlink target %q escapes package boundaries", targetPath.String())
				continue
			}

			// Loop Protection
			if visited[resolvedPath] {
				ctx.ModuleErrorf("circular symlink loop detected at %q", f.String())
				continue
			}
			visited[resolvedPath] = true

			// Recursively glob inside the target physical directory
			targetFiles := androidResourceGlobInternal(ctx, targetPath, visited)
			delete(visited, resolvedPath)

			// Map back to virtual paths to preserve qualifiers for AAPT2
			for _, tf := range targetFiles {
				relPath := strings.TrimPrefix(tf.String(), targetPath.String()+"/")
				virtualPath := android.PathForSource(ctx, filepath.Join(f.String(), relPath))
				files = append(files, virtualPath)

				// Register physical targets in Soong so they are mounted in sandbox
				ctx.AddNinjaFileDeps(tf.String())
			}
			continue
		}
		files = append(files, f)
	}
	return files
}

type overlayType int

const (
	device overlayType = iota + 1
	product
)

// @auto-generate: gob
type rroDir struct {
	path        android.Path
	overlayType overlayType
}

type overlayGlobResult struct {
	dir         string
	paths       android.DirectorySortedPaths
	overlayType overlayType
}

var overlayDataKey = android.NewOnceKey("overlayDataKey")

type globbedResourceDir struct {
	dir   android.Path
	files android.Paths
}

func overlayResourceGlob(ctx android.ModuleContext, a *aapt, dir android.Path) (res []globbedResourceDir,
	rroDirs []rroDir) {

	overlayData := ctx.Config().Once(overlayDataKey, func() interface{} {
		var overlayData []overlayGlobResult

		appendOverlayData := func(overlayDirs []string, t overlayType) {
			for i := range overlayDirs {
				// Iterate backwards through the list of overlay directories so that the later, lower-priority
				// directories in the list show up earlier in the command line to aapt2.
				overlay := overlayDirs[len(overlayDirs)-1-i]
				var result overlayGlobResult
				result.dir = overlay
				result.overlayType = t

				files, err := ctx.GlobWithDeps(filepath.Join(overlay, "**/*"), androidResourceIgnoreFilenames)
				if err != nil {
					ctx.ModuleErrorf("failed to glob resource dir %q: %s", overlay, err.Error())
					continue
				}
				var paths android.Paths
				for _, f := range files {
					if !strings.HasSuffix(f, "/") {
						paths = append(paths, android.PathForSource(ctx, f))
					}
				}
				result.paths = android.PathsToDirectorySortedPaths(paths)
				overlayData = append(overlayData, result)
			}
		}

		appendOverlayData(ctx.Config().DeviceResourceOverlays(), device)
		appendOverlayData(ctx.Config().ProductResourceOverlays(), product)
		return overlayData
	}).([]overlayGlobResult)

	// Runtime resource overlays (RRO) may be turned on by the product config for some modules
	rroEnabled := a.IsRROEnforced(ctx)

	for _, data := range overlayData {
		files := data.paths.PathsInDirectory(filepath.Join(data.dir, dir.String()))
		if len(files) > 0 {
			overlayModuleDir := android.PathForSource(ctx, data.dir, dir.String())

			// If enforce RRO is enabled for this module and this overlay is not in the
			// exclusion list, ignore the overlay.  The list of ignored overlays will be
			// passed to Make to be turned into an RRO package.
			if rroEnabled && !ctx.Config().EnforceRROExcludedOverlay(overlayModuleDir.String()) {
				rroDirs = append(rroDirs, rroDir{overlayModuleDir, data.overlayType})
			} else {
				res = append(res, globbedResourceDir{
					dir:   overlayModuleDir,
					files: files,
				})
			}
		}
	}

	return res, rroDirs
}
