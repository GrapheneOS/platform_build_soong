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

// context.go defines the Context struct, which represents the runtime environment
// required by dex2oat. It constructs this environment by reading configuration files
// directly from the EROFS images. This includes parsing system properties, identifying
// the bootclasspath from protobuf files, extracting the primary and extension boot images,
// and resolving shared library dependencies from permission XMLs.
package dexopt_tools_lib

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// HostPath represents an absolute path on the host machine to a file that has been
// extracted ("pulled") from a device filesystem image. Using a distinct type
// prevents confusing these paths with native host tools or device-side absolute paths.
type HostPath string

func (h HostPath) String() string {
	return string(h)
}

// SharedLibrary represents a shared Java library on the device, parsed from
// system configuration files (e.g., /system/etc/permissions/*.xml).
type SharedLibrary struct {
	Name string
	Path string
	Deps []string
}

// Filesystem abstracts the device's partitions, allowing the host to query
// and extract ("pull") files from the compressed partition images on-demand.
// This allows tools to interact with device paths as if the partition was mounted.
type Filesystem interface {
	// PullFiles extracts the requested device paths from the partition images
	// into a local host staging directory and returns their corresponding HostPaths.
	// It only extracts what is requested, minimizing disk I/O.
	PullFiles(devicePaths []string) ([]HostPath, error)

	// GetFileOnHost translates a device absolute path into its expected
	// absolute path in the host staging directory, without performing any extraction.
	GetFileOnHost(devicePath string) HostPath

	// ListDir returns a list of device paths contained within the given directory.
	// If dirsOnly is true, it filters out files and only returns subdirectories.
	ListDir(devicePath string, dirsOnly bool) ([]string, error)

	// Exists checks whether a given path exists within the device filesystem.
	Exists(devicePath string) (bool, error)

	// Cleanup removes the host staging directories and any extracted files.
	Cleanup() error
}

// Context holds the runtime environment state required by dex2oat.
// It bundles the boot images, classpaths, and extracted shared libraries needed
// to replicate the on-device compilation environment on the host.
type Context struct {
	BootImageDir    string
	BootImages      []string
	ToolPaths       map[string]string
	Properties      map[string]string
	Classpaths      map[string][]string
	SharedLibraries map[string]*SharedLibrary
	Fs              Filesystem
}

// NewContext initializes a compilation Context. It extracts and parses property files,
// classpaths, boot images, and shared libraries from the provided Filesystem.
func NewContext(bootImageDir string, toolPaths map[string]string, fs Filesystem) (*Context, error) {
	ctx := Context{
		BootImageDir:    bootImageDir,
		ToolPaths:       toolPaths,
		SharedLibraries: make(map[string]*SharedLibrary),
		Fs:              fs,
	}

	props, err := loadProperties(fs)
	if err != nil {
		return nil, fmt.Errorf("failed to load properties: %w", err)
	}
	ctx.Properties = props

	classpaths, err := ctx.InitClasspaths()
	if err != nil {
		return nil, fmt.Errorf("failed to init class paths: %w", err)
	}
	ctx.Classpaths = classpaths

	bootImages, err := ctx.InitPrimaryBootImage()
	if err != nil {
		return nil, fmt.Errorf("failed to init primary boot image: %w", err)
	}
	ctx.BootImages = append(ctx.BootImages, bootImages)

	mainlineBootImages, err := ctx.InitMainlineBootImageExtension()
	if err != nil {
		return nil, fmt.Errorf("failed to init mainline boot image extension: %w", err)
	}
	if mainlineBootImages != "" {
		ctx.BootImages = append(ctx.BootImages, mainlineBootImages)
	}

	sharedLibs, err := ctx.InitSharedLibraries()
	if err != nil {
		return nil, fmt.Errorf("failed to init shared libraries: %w", err)
	}
	ctx.SharedLibraries = sharedLibs

	return &ctx, nil
}

// Cleanup releases any temporary host resources and staging directories tied to this context.
func (ctx *Context) Cleanup() error {
	return ctx.Fs.Cleanup()
}

// GetBootImageDir returns the host path to the directory containing the extracted boot images.
// If includeIsa is true, it appends the target instruction set architecture subdirectory.
func (ctx *Context) GetBootImageDir(includeIsa bool) string {
	dir := ctx.BootImageDir
	if includeIsa {
		dir = filepath.Join(dir, ctx.GetInstructionSet())
	}
	return dir
}

// GetBootImage returns the full host path to a specific boot image file.
func (ctx *Context) GetBootImage(file string, includeIsa bool) string {
	return filepath.Join(ctx.GetBootImageDir(includeIsa), file)
}

// GetBootImages returns a list of host paths for all loaded boot images.
func (ctx *Context) GetBootImages(includeIsa bool) []string {
	var images []string
	for _, file := range ctx.BootImages {
		images = append(images, ctx.GetBootImage(file, includeIsa))
	}
	return images
}

// GetHostTool resolves the path to a required build tool (e.g., aapt2, dex2oat) on the host.
func (ctx *Context) GetHostTool(tool string) (string, error) {
	if path, ok := ctx.ToolPaths[tool]; ok {
		return path, nil
	}
	return "", fmt.Errorf("tool path not found for: %s", tool)
}

// GetProperty retrieves the value of a system property parsed from the device's build.prop files.
func (ctx *Context) GetProperty(key string) string {
	return ctx.Properties[key]
}

// GetAbi returns the primary application binary interface (ABI) for the device.
func (ctx *Context) GetAbi() string {
	abilist := ctx.GetProperty("ro.product.cpu.abilist")
	parts := strings.Split(abilist, ",")
	if len(parts) > 0 {
		return parts[0]
	}
	return ""
}

// GetInstructionSet translates the primary ABI into its corresponding ART instruction set architecture (ISA).
func (ctx *Context) GetInstructionSet() string {
	mapping := map[string]string{
		"armeabi-v7a": "arm",
		"arm64-v8a":   "arm64",
		"x86":         "x86",
		"x86_64":      "x86_64",
		"riscv64":     "riscv64",
	}
	if isa, ok := mapping[ctx.GetAbi()]; ok {
		return isa
	}
	return ""
}

// GetClasspath returns the list of device paths associated with a specific classpath
// variable (e.g., "BOOTCLASSPATH", "DEX2OATBOOTCLASSPATH").
func (ctx *Context) GetClasspath(key string) []string {
	return ctx.Classpaths[key]
}

// GetSharedLibrary looks up a parsed SharedLibrary by its name.
func (ctx *Context) GetSharedLibrary(name string) *SharedLibrary {
	if lib, ok := ctx.SharedLibraries[name]; ok {
		return lib
	}
	return nil
}

// GetFileOnHost exposes the underlying Filesystem's GetFileOnHost translation.
func (ctx *Context) GetFileOnHost(devicePath string) HostPath {
	return ctx.Fs.GetFileOnHost(devicePath)
}

// GetApexRoots queries the Filesystem to find all active APEX modules mounted under /apex.
func (ctx *Context) GetApexRoots() ([]string, error) {
	paths, err := ctx.Fs.ListDir("/apex", false)
	if err != nil {
		return nil, err
	}

	var roots []string
	for _, path := range paths {
		name := filepath.Base(path)
		if !strings.Contains(name, "@") && name != "sharedlibs" {
			roots = append(roots, path)
		}
	}
	return roots, nil
}

type permissionsXml struct {
	XMLName   xml.Name         `xml:"permissions"`
	Libraries []libraryXmlNode `xml:"library"`
}

type configXml struct {
	XMLName   xml.Name         `xml:"config"`
	Libraries []libraryXmlNode `xml:"library"`
}

type libraryXmlNode struct {
	Name       string `xml:"name,attr"`
	File       string `xml:"file,attr"`
	Dependency string `xml:"dependency,attr"`
}

// InitSharedLibraries scans the device partitions for XML permission/config files,
// parses them to identify shared Java libraries, and tracks their dependency trees.
func (ctx *Context) InitSharedLibraries() (map[string]*SharedLibrary, error) {
	res := make(map[string]*SharedLibrary)

	apexRoots, err := ctx.GetApexRoots()
	if err != nil {
		return nil, err
	}

	roots := append([]string{"/system", "/vendor", "/odm", "/product", "/system_ext"}, apexRoots...)
	var xmlDirsToCheck []string
	for _, root := range roots {
		xmlDirsToCheck = append(xmlDirsToCheck, filepath.Join(root, "etc/permissions"))
	}

	if sku := ctx.GetProperty("ro.boot.product.hardware.sku"); sku != "" {
		xmlDirsToCheck = append(xmlDirsToCheck, filepath.Join("/odm/etc/permissions/sku_"+sku))
	}
	if sku := ctx.GetProperty("ro.boot.product.vendor.sku"); sku != "" {
		xmlDirsToCheck = append(xmlDirsToCheck, filepath.Join("/vendor/etc/permissions/sku_"+sku))
	}
	if sku := ctx.GetProperty("ro.boot.hardware.sku"); sku != "" {
		xmlDirsToCheck = append(xmlDirsToCheck, filepath.Join("/product/etc/permissions/sku_"+sku))
	}

	var xmlDirs []string
	for _, dir := range xmlDirsToCheck {
		exists, err := ctx.Fs.Exists(dir)
		if err != nil {
			return nil, err
		}
		if exists {
			xmlDirs = append(xmlDirs, dir)
		}
	}

	var xmlFiles []string
	for _, dir := range xmlDirs {
		files, err := ctx.Fs.ListDir(dir, false)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if strings.HasSuffix(f, ".xml") {
				xmlFiles = append(xmlFiles, f)
			}
		}
	}

	hostPaths, err := ctx.Fs.PullFiles(xmlFiles)
	if err != nil {
		return nil, err
	}

	bootClasspathSet := make(map[string]bool)
	for _, jar := range ctx.GetClasspath("BOOTCLASSPATH") {
		bootClasspathSet[jar] = true
	}

	for _, hostPath := range hostPaths {
		data, err := os.ReadFile(string(hostPath))
		if err != nil {
			return nil, fmt.Errorf("failed to read permissions xml %s: %w", hostPath, err)
		}

		var nodes []libraryXmlNode

		var permXml permissionsXml
		if err := xml.Unmarshal(data, &permXml); err == nil && permXml.XMLName.Local == "permissions" {
			nodes = permXml.Libraries
		} else {
			var cfgXml configXml
			if err := xml.Unmarshal(data, &cfgXml); err == nil && cfgXml.XMLName.Local == "config" {
				nodes = cfgXml.Libraries
			}
		}

		for _, node := range nodes {
			if node.Name != "" && node.File != "" {
				if bootClasspathSet[node.File] {
					continue
				}

				deps := []string{}
				if node.Dependency != "" {
					deps = strings.Split(node.Dependency, ":")
				}

				res[node.Name] = &SharedLibrary{
					Name: node.Name,
					Path: node.File,
					Deps: deps,
				}
			}
		}
	}

	var libraryPaths []string
	for _, lib := range res {
		libraryPaths = append(libraryPaths, lib.Path)
	}

	// Enforce determinism by sorting extracted map values before pulling.
	sort.Strings(libraryPaths)

	if _, err := ctx.Fs.PullFiles(libraryPaths); err != nil {
		return nil, err
	}

	return res, nil
}

// InitClasspaths uses the device's derive_classpath tool against the extracted bootclasspath.pb
// files to resolve the actual runtime classpaths.
func (ctx *Context) InitClasspaths() (map[string][]string, error) {
	var pbFiles []string

	apexRoots, err := ctx.GetApexRoots()
	if err != nil {
		return nil, err
	}

	roots := append([]string{"/system"}, apexRoots...)
	for _, root := range roots {
		pbFile := filepath.Join(root, "etc/classpaths/bootclasspath.pb")
		exists, err := ctx.Fs.Exists(pbFile)
		if err != nil {
			return nil, err
		}
		if exists {
			pbFiles = append(pbFiles, pbFile)
		}
	}

	if _, err := ctx.Fs.PullFiles(pbFiles); err != nil {
		return nil, err
	}

	deriveTool, err := ctx.GetHostTool("derive_classpath")
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(
		deriveTool,
		"--glob-pattern-prefix="+string(ctx.Fs.GetFileOnHost("/")),
		"--override-device-sdk-version="+ctx.GetProperty("ro.build.version.sdk"),
		"--override-device-codename="+ctx.GetProperty("ro.build.version.codename"),
		"--override-device-known-codenames="+ctx.GetProperty("ro.build.version.known_codenames"),
		"/proc/self/fd/1",
	)

	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("derive_classpath failed: %w", err)
	}

	tokenized := make(map[string][]string)
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 {
			tokenized[fields[1]] = strings.Split(fields[2], ":")
		}
	}

	res := make(map[string][]string)
	for _, key := range []string{"DEX2OATBOOTCLASSPATH", "BOOTCLASSPATH"} {
		res[key] = tokenized[key]
		if _, err := ctx.Fs.PullFiles(res[key]); err != nil {
			return nil, err
		}
	}

	return res, nil
}

// InitPrimaryBootImage locates and pulls the primary boot image (boot.art) and its
// associated .oat and .vdex files from the device filesystem to the host.
func (ctx *Context) InitPrimaryBootImage() (string, error) {
	instructionSet := ctx.GetInstructionSet()
	jars := ctx.GetClasspath("DEX2OATBOOTCLASSPATH")
	bootImageFile := "boot.art"
	bootImageDir := ctx.GetBootImageDir(true)

	// Try to pull from device first (mirroring ErofsImageContext.py)
	bootImageFiles := []string{bootImageFile}
	if len(jars) > 0 {
		for _, jar := range jars[1:] {
			name := strings.TrimSuffix(filepath.Base(jar), filepath.Ext(jar))
			bootImageFiles = append(bootImageFiles, fmt.Sprintf("boot-%s.art", name))
		}
	}

	var allFiles []string
	for _, f := range bootImageFiles {
		name := strings.TrimSuffix(f, ".art")
		for _, suffix := range []string{".art", ".oat", ".vdex"} {
			allFiles = append(allFiles, name+suffix)
		}
	}

	bootImageDirOnDevice := filepath.Join("/system/framework/", instructionSet)
	var devicePaths []string
	for _, f := range allFiles {
		devicePaths = append(devicePaths, filepath.Join(bootImageDirOnDevice, f))
	}

	// Check if the primary image exists on device
	if exists, err := ctx.Fs.Exists(devicePaths[0]); err != nil {
		return "", err
	} else if !exists {
		return "", fmt.Errorf("%s doesn't exist", devicePaths[0])
	}

	hostPaths, err := ctx.Fs.PullFiles(devicePaths)
	if err == nil {
		if err := os.MkdirAll(bootImageDir, 0755); err != nil {
			return "", err
		}
		for i, f := range allFiles {
			if err := ctx.copyFile(string(hostPaths[i]), filepath.Join(bootImageDir, f)); err != nil {
				return "", err
			}
		}
	}
	return bootImageFile, nil
}

// InitMainlineBootImageExtension locates and pulls the mainline extension boot image,
// which is required if the bootclasspath contains jars beyond the primary dex2oat bootclasspath.
func (ctx *Context) InitMainlineBootImageExtension() (string, error) {
	instructionSet := ctx.GetInstructionSet()
	dex2oatBcpSet := make(map[string]bool)
	for _, jar := range ctx.GetClasspath("DEX2OATBOOTCLASSPATH") {
		dex2oatBcpSet[jar] = true
	}

	var extensionJars []string
	for _, jar := range ctx.GetClasspath("BOOTCLASSPATH") {
		if !dex2oatBcpSet[jar] {
			extensionJars = append(extensionJars, jar)
		}
	}

	if len(extensionJars) == 0 {
		return "", nil
	}

	primaryBootImages := ctx.GetBootImages(false)
	primaryBootImage := filepath.Base(primaryBootImages[0])
	primaryName := strings.TrimSuffix(primaryBootImage, filepath.Ext(primaryBootImage))
	extName := strings.TrimSuffix(filepath.Base(extensionJars[0]), filepath.Ext(extensionJars[0]))
	bootImageFile := fmt.Sprintf("%s-%s.art", primaryName, extName)

	bootImageDir := ctx.GetBootImageDir(true)

	// Try to pull from device first
	allFiles := []string{}
	for _, suffix := range []string{".art", ".oat", ".vdex"} {
		allFiles = append(allFiles, strings.TrimSuffix(bootImageFile, ".art")+suffix)
	}

	bootImageDirOnDevice := filepath.Join("/system/framework/", instructionSet)
	var devicePaths []string
	for _, f := range allFiles {
		devicePaths = append(devicePaths, filepath.Join(bootImageDirOnDevice, f))
	}

	if exists, err := ctx.Fs.Exists(devicePaths[0]); err != nil {
		return "", err
	} else if !exists {
		return "", fmt.Errorf("%s doesn't exist", devicePaths[0])
	}

	hostPaths, err := ctx.Fs.PullFiles(devicePaths)
	if err == nil {
		if err := os.MkdirAll(bootImageDir, 0755); err != nil {
			return "", err
		}
		for i, f := range allFiles {
			if err := ctx.copyFile(string(hostPaths[i]), filepath.Join(bootImageDir, f)); err != nil {
				return "", err
			}
		}
	}
	return bootImageFile, nil
}

func (ctx *Context) copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}
