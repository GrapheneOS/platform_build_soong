// Copyright 2026 Google Inc. All rights reserved.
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

// Package dexopt_tools_lib provides the core functionality for extracting and
// analyzing the state of Android filesystem images.
//
// erofs.go implements a virtual filesystem over EROFS partition images and APEX files.
// It allows the dexopt tools to transparently read device paths (e.g., /system/app/MyApp.apk)
// by extracting the required files on-demand using fsck.erofs and dump.erofs.
// It also provides prefetching capabilities to speed up batch extractions.
package dexopt_tools_lib

import (
	"android/soong/third_party/zip"
	"bytes"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// ErofsFilesystem implements the Filesystem interface over EROFS partition images.
// It utilizes host tools (fsck.erofs, dump.erofs) to map, inspect, and extract files
// without needing to mount the images. It also natively handles extracting payloads
// from APEX files to simulate the /apex mount hierarchy.
type ErofsFilesystem struct {
	DeviceFsDir    string
	BootImageDir   string
	ToolPaths      map[string]string
	PartitionImgs  map[string]string
	Apexes         map[string]string
	ApexStagingDir string
	ApexProtoPath  string
}

// NewErofsFilesystem initializes the EROFS filesystem wrapper. It automatically triggers
// a prefetch of highly accessed directories (like /app, /framework) and identifies APEX payloads.
func NewErofsFilesystem(contextDir string, partitionImgs map[string]string, toolPaths map[string]string, apexProtoPath string) *ErofsFilesystem {
	fs := &ErofsFilesystem{
		DeviceFsDir:    filepath.Join(contextDir, "fs"),
		BootImageDir:   filepath.Join(contextDir, "boot_images"),
		ToolPaths:      toolPaths,
		PartitionImgs:  make(map[string]string),
		Apexes:         make(map[string]string),
		ApexStagingDir: filepath.Join(contextDir, "apex_extracted"),
		ApexProtoPath:  apexProtoPath,
	}

	for k, v := range partitionImgs {
		fs.PartitionImgs[k] = v
	}
	if sysImg, ok := fs.PartitionImgs["/system"]; ok {
		fs.PartitionImgs["/"] = sysImg
	}

	var prefetchDirs []string
	for _, partition := range []string{"/system", "/system_ext", "/product", "/vendor", "/odm"} {
		for _, target := range prefetchTargets {
			prefetchDirs = append(prefetchDirs, filepath.ToSlash(filepath.Join(partition, target)))
		}
	}
	fs.prefetch(prefetchDirs)

	if err := fs.identifyApexes(); err != nil {
		log.Fatal(err)
	}

	return fs
}

var prefetchTargets = []string{
	"app", "priv-app", "framework", "apex",
	"etc/permissions", "etc/classpaths", "etc/dexpreopt_exclude.txt",
}

var apexPrefetchTargets = []string{
	"javalib", "etc/permissions", "etc/classpaths",
}

func isPrefetchTarget(devicePath string) bool {
	if strings.HasPrefix(devicePath, "/apex/") {
		parts := strings.Split(strings.TrimPrefix(devicePath, "/"), "/")
		if len(parts) < 3 {
			return false
		}
		rest := strings.Join(parts[2:], "/")
		for _, target := range apexPrefetchTargets {
			if rest == target || strings.HasPrefix(rest, target+"/") {
				return true
			}
		}
		return false
	}

	for _, partition := range []string{"/system", "/system_ext", "/product", "/vendor", "/odm"} {
		for _, target := range prefetchTargets {
			prefix := filepath.ToSlash(filepath.Join(partition, target))
			if devicePath == prefix || strings.HasPrefix(devicePath, prefix+"/") {
				return true
			}
		}
	}
	return false
}

// prefetch acts as an optimization to batch-extract frequently accessed directories
// in the background. This drastically reduces the overhead of invoking fsck.erofs
// repeatedly for individual files.
func (fs *ErofsFilesystem) prefetch(deviceDirs []string) {
	if err := os.MkdirAll(fs.DeviceFsDir, 0755); err != nil {
		return
	}

	fsckTool, ok := fs.ToolPaths["fsck.erofs"]
	if !ok {
		return
	}

	var wg sync.WaitGroup
	for _, devicePath := range deviceDirs {
		wg.Add(1)
		go func(deviceDir string) {
			defer wg.Done()

			dest := fs.GetFileOnHost(deviceDir)

			if _, err := os.Stat(string(dest)); err == nil {
				return // Already extracted
			}

			img, internalPath := fs.getImgAndInternalPath(deviceDir)
			if img == "" {
				return
			}

			if err := os.MkdirAll(filepath.Dir(string(dest)), 0755); err != nil {
				return
			}

			cmd := exec.Command(fsckTool, "--extract="+string(dest), "--path="+internalPath, "--force", "--overwrite", img)
			_ = cmd.Run() // Ignore errors, it's an optimization
		}(devicePath)
	}

	wg.Wait()
}

// Cleanup removes the device staging directory and the APEX extraction directory,
// preventing disk bloat across successive build actions.
func (fs *ErofsFilesystem) Cleanup() error {
	var errs []string
	if err := os.RemoveAll(fs.DeviceFsDir); err != nil {
		errs = append(errs, fmt.Sprintf("failed to clean fs dir: %v", err))
	}
	if err := os.RemoveAll(fs.ApexStagingDir); err != nil {
		errs = append(errs, fmt.Sprintf("failed to clean apex staging dir: %v", err))
	}
	if len(errs) > 0 {
		return fmt.Errorf("cleanup failed: %s", strings.Join(errs, "; "))
	}
	return nil
}

// identifyApexes scans the standard partitions for .apex files, extracts them,
// decodes their manifests to determine the module name, and registers their payload images.
func (fs *ErofsFilesystem) identifyApexes() error {
	if err := os.MkdirAll(fs.ApexStagingDir, 0755); err != nil {
		return err
	}

	var wg sync.WaitGroup
	errChan := make(chan error, 100) // Buffer to prevent goroutine blocking
	var mapMu sync.Mutex             // Mutex to protect fs.Apexes writes

	for _, partition := range []string{"/system", "/system_ext", "/product", "/vendor", "/odm"} {
		apexDir := filepath.Join(partition, "apex")
		apexes, err := fs.ListDir(apexDir, false)
		if err != nil {
			continue // Partition might not have apexes
		}

		for _, apexDevicePath := range apexes {
			if !strings.HasSuffix(apexDevicePath, ".apex") {
				continue
			}

			wg.Add(1)
			go func(devicePath string) {
				defer wg.Done()

				hostPaths, err := fs.PullFiles([]string{devicePath})
				if err != nil {
					errChan <- fmt.Errorf("failed to pull %s: %w", devicePath, err)
					return
				}

				apexHostPath := string(hostPaths[0])
				extractedDir := filepath.Join(fs.ApexStagingDir, strings.TrimSuffix(filepath.Base(devicePath), ".apex"))

				if err := os.MkdirAll(extractedDir, 0755); err != nil {
					errChan <- err
					return
				}

				if err := fs.extractApex(apexHostPath, extractedDir); err != nil {
					errChan <- fmt.Errorf("failed to extract apex %s: %w", devicePath, err)
					return
				}

				moduleName, err := fs.getApexModuleName(filepath.Join(extractedDir, "apex_manifest.pb"))
				if err != nil {
					errChan <- fmt.Errorf("failed to get module name for %s: %w", devicePath, err)
					return
				}

				payloadImg := filepath.Join(extractedDir, "apex_payload.img")
				for _, target := range apexPrefetchTargets {
					dest := string(fs.GetFileOnHost(filepath.Join("/apex", moduleName, target)))
					if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
						continue
					}
					// Use fsck.erofs to extract from the payload image
					cmd := exec.Command(fs.ToolPaths["fsck.erofs"], "--extract="+dest, "--path=/"+target, "--force", "--overwrite", payloadImg)
					_ = cmd.Run() // optimization: ignore errors (target might not exist in this APEX)
				}

				mapMu.Lock()
				fs.Apexes[moduleName] = payloadImg
				mapMu.Unlock()

			}(apexDevicePath)
		}
	}

	wg.Wait()
	close(errChan)

	for err := range errChan {
		return err
	}

	return nil
}

// extractApex unzips an APEX file. It includes protections against directory traversal
// and is optimized to only extract the required payload image and manifest.
func (fs *ErofsFilesystem) extractApex(zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	extractFile := func(f *zip.File, dest string) error {
		// Prevent directory traversal attacks during extraction.
		cleanDest := filepath.Clean(dest)
		if !strings.HasPrefix(cleanDest, filepath.Clean(destDir)+string(os.PathSeparator)) {
			return fmt.Errorf("illegal file path attempted traversal: %s", dest)
		}

		rc, err := f.Open()
		if err != nil {
			return err
		}
		defer rc.Close()

		if err := os.MkdirAll(filepath.Dir(cleanDest), 0755); err != nil {
			return err
		}

		out, err := os.OpenFile(cleanDest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
		if err != nil {
			return err
		}
		defer out.Close()

		_, err = io.Copy(out, rc)
		return err
	}

	// Check for CAPEX (Compressed APEX). If found, extract it and recurse.
	for _, f := range r.File {
		if f.Name == "original_apex" {
			tmpPath := filepath.Join(destDir, "original_apex.tmp")
			if err := extractFile(f, tmpPath); err != nil {
				return err
			}
			defer os.Remove(tmpPath)
			return fs.extractApex(tmpPath, destDir)
		}
	}

	// OPTIMIZATION: Only extract the specific files we actually need.
	// We ignore certs, META-INF, and other boilerplate.
	neededFiles := map[string]bool{
		"apex_payload.img": true,
		"apex_manifest.pb": true,
	}

	for _, f := range r.File {
		if neededFiles[f.Name] {
			if err := extractFile(f, filepath.Join(destDir, f.Name)); err != nil {
				return err
			}
		}
	}
	return nil
}

var apexNameRegex = regexp.MustCompile(`name:\s*"(.*)"`)

// getApexModuleName decodes an apex_manifest.pb using aprotoc to extract the module's name.
func (fs *ErofsFilesystem) getApexModuleName(manifestPb string) (string, error) {
	aprotoc, ok := fs.ToolPaths["aprotoc"]
	if !ok {
		return "", fmt.Errorf("aprotoc not found")
	}

	if fs.ApexProtoPath == "" {
		return "", fmt.Errorf("apex_manifest.proto path was not provided to context")
	}

	data, err := os.ReadFile(manifestPb)
	if err != nil {
		return "", err
	}

	cmd := exec.Command(aprotoc, "--decode=apex.proto.ApexManifest", fmt.Sprintf("--proto_path=%s", filepath.Dir(fs.ApexProtoPath)), fs.ApexProtoPath)
	cmd.Stdin = bytes.NewReader(data)
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("aprotoc decode failed: %w", err)
	}

	matches := apexNameRegex.FindSubmatch(output)
	if len(matches) > 1 {
		return string(matches[1]), nil
	}

	return "", fmt.Errorf("could not find apex module name in %s", manifestPb)
}

// GetFileOnHost translates a device-side path into a host-side staging path.
func (fs *ErofsFilesystem) GetFileOnHost(devicePath string) HostPath {
	relPath := strings.TrimPrefix(devicePath, "/")
	return HostPath(filepath.Join(fs.DeviceFsDir, relPath))
}

// getImgAndInternalPath determines which partition image contains the requested devicePath
// and returns the image file along with the relative internal path inside that image.
func (fs *ErofsFilesystem) getImgAndInternalPath(devicePath string) (string, string) {
	if strings.HasPrefix(devicePath, "/apex/") {
		parts := strings.Split(strings.TrimPrefix(devicePath, "/"), "/")
		if len(parts) >= 2 {
			moduleName := parts[1]
			if apexImg, ok := fs.Apexes[moduleName]; ok {
				return apexImg, "/" + strings.Join(parts[2:], "/")
			}
		}
	}

	var prefixes []string
	for p := range fs.PartitionImgs {
		if p != "/" {
			prefixes = append(prefixes, p)
		}
	}
	sort.Slice(prefixes, func(i, j int) bool {
		return len(prefixes[i]) > len(prefixes[j])
	})

	for _, prefix := range prefixes {
		if strings.HasPrefix(devicePath, prefix+"/") || devicePath == prefix {
			img := fs.PartitionImgs[prefix]
			internalPath := strings.TrimPrefix(devicePath, prefix)
			if internalPath == "" {
				internalPath = "/"
			}
			if prefix == "/system" {
				internalPath = devicePath
			}
			return img, internalPath
		}
	}

	if rootImg, ok := fs.PartitionImgs["/"]; ok {
		return rootImg, devicePath
	}

	return "", ""
}

// PullFiles extracts specific files from their respective EROFS images into the
// host staging directory. It skips extraction if the file already exists on the host.
func (fs *ErofsFilesystem) PullFiles(devicePaths []string) ([]HostPath, error) {
	if err := os.MkdirAll(fs.DeviceFsDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create device fs dir: %w", err)
	}

	fsckTool, ok := fs.ToolPaths["fsck.erofs"]
	if !ok {
		return nil, fmt.Errorf("fsck.erofs not found")
	}

	var hostPaths []HostPath
	for _, devicePath := range devicePaths {
		if !isPrefetchTarget(devicePath) {
			log.Printf("PullFiles: access to non-prefetched path: %s", devicePath)
		}
		dest := fs.GetFileOnHost(devicePath)
		hostPaths = append(hostPaths, dest)

		if _, err := os.Stat(string(dest)); err == nil {
			continue // Already extracted
		}

		img, internalPath := fs.getImgAndInternalPath(devicePath)
		if img == "" {
			continue
		}

		if err := os.MkdirAll(filepath.Dir(string(dest)), 0755); err != nil {
			return nil, fmt.Errorf("failed to create dir %s: %w", filepath.Dir(string(dest)), err)
		}

		cmd := exec.Command(fsckTool, "--extract="+string(dest), "--path="+internalPath, "--force", "--overwrite", img)
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("fsck.erofs failed for %s: %w", devicePath, err)
		}
	}

	var missing []string
	for _, p := range devicePaths {
		if _, err := os.Stat(string(fs.GetFileOnHost(p))); os.IsNotExist(err) {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("failed to pull required files from images: %v", missing)
	}

	return hostPaths, nil
}

// Exists determines if a path is present in the filesystem. For prefetched targets,
// it checks the host directory. For dynamic targets, it invokes dump.erofs to inspect the image.
func (fs *ErofsFilesystem) Exists(devicePath string) (bool, error) {
	if isPrefetchTarget(devicePath) {
		hostPath := fs.GetFileOnHost(devicePath)
		_, err := os.Stat(string(hostPath))
		if err == nil {
			return true, nil
		}
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}

	log.Printf("Exists: access to non-prefetched path: %s", devicePath)

	img, internalPath := fs.getImgAndInternalPath(devicePath)
	if img == "" {
		return false, nil
	}

	dumpTool, ok := fs.ToolPaths["dump.erofs"]
	if !ok {
		return false, fmt.Errorf("dump.erofs not found")
	}

	cmd := exec.Command(dumpTool, "--path="+internalPath, img)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		// dump.erofs might return a non-zero exit code on failure depending on version
	}

	if strings.Contains(stderr.String(), "<E>") {
		return false, nil
	}

	return true, nil
}

// ListDir returns the contents of a directory. It handles the virtual /apex directory
// routing and falls back to dump.erofs --ls for non-prefetched locations.
func (fs *ErofsFilesystem) ListDir(devicePath string, dirsOnly bool) ([]string, error) {
	if devicePath == "/apex" || devicePath == "/apex/" {
		var results []string
		for moduleName := range fs.Apexes {
			results = append(results, filepath.ToSlash(filepath.Join("/apex", moduleName)))
		}
		return results, nil
	}

	if isPrefetchTarget(devicePath) {
		hostPath := fs.GetFileOnHost(devicePath)
		entries, err := os.ReadDir(string(hostPath))
		if err != nil {
			if os.IsNotExist(err) {
				return nil, nil // Return empty list if not found, matching dump.erofs fallback behavior
			}
			return nil, err
		}

		var results []string
		for _, entry := range entries {
			if dirsOnly && !entry.IsDir() {
				continue
			}
			results = append(results, filepath.ToSlash(filepath.Join(devicePath, entry.Name())))
		}
		return results, nil
	}

	log.Printf("ListDir: access to non-prefetched path: %s", devicePath)

	img, internalPath := fs.getImgAndInternalPath(devicePath)
	if img == "" {
		return nil, nil
	}

	dumpTool, ok := fs.ToolPaths["dump.erofs"]
	if !ok {
		return nil, fmt.Errorf("dump.erofs not found")
	}

	cmd := exec.Command(dumpTool, "--path="+internalPath, "--ls", img)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("dump.erofs failed for list dir %s: %w", devicePath, err)
	}

	var results []string
	for _, line := range strings.Split(string(output), "\n") {
		if strings.Contains(line, "NID TYPE  FILENAME") || strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 3 || parts[2] == "." || parts[2] == ".." {
			continue
		}
		if dirsOnly && parts[1] != "2" { // 2 is EROFS_FT_DIR
			continue
		}
		results = append(results, filepath.ToSlash(filepath.Join(devicePath, parts[2])))
	}
	return results, nil
}
