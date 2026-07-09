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

package main

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"android/soong/cmd/dexopt_tools/dexopt_tools_lib"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func must2[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

type mockFs struct {
	hostRoot   string
	failOnApks bool // Add this flag
}

func (m *mockFs) PullFiles(devicePaths []dexopt_tools_lib.DevicePath) ([]dexopt_tools_lib.HostPath, error) {
	var res []dexopt_tools_lib.HostPath
	for _, p := range devicePaths {
		// Simulate failure only when pulling APKs
		if m.failOnApks && strings.HasSuffix(p.String(), ".apk") {
			return nil, fmt.Errorf("mock error: simulated pull failure for %s", p)
		}

		hostPath := m.GetFileOnHost(p)
		if _, err := os.Stat(hostPath.String()); os.IsNotExist(err) {
			os.MkdirAll(filepath.Dir(hostPath.String()), 0755)
			os.WriteFile(hostPath.String(), []byte("mock pulled content"), 0644)
		}
		res = append(res, hostPath)
	}
	return res, nil
}

func (m *mockFs) GetFileOnHost(devicePath dexopt_tools_lib.DevicePath) dexopt_tools_lib.HostPath {
	return dexopt_tools_lib.HostPath(filepath.Join(m.hostRoot, devicePath.String()))
}

func (m *mockFs) ListDir(devicePath dexopt_tools_lib.DevicePath, dirsOnly bool) ([]dexopt_tools_lib.DevicePath, error) {
	hostPath := m.GetFileOnHost(devicePath).String()
	entries, err := os.ReadDir(hostPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var res []dexopt_tools_lib.DevicePath
	for _, e := range entries {
		if dirsOnly && !e.IsDir() {
			continue
		}
		res = append(res, dexopt_tools_lib.DevicePath(filepath.Join(devicePath.String(), e.Name())))
	}
	return res, nil
}

func (m *mockFs) Exists(devicePath dexopt_tools_lib.DevicePath) (bool, error) {
	hostPath := m.GetFileOnHost(devicePath).String()
	_, err := os.Stat(hostPath)
	return err == nil, nil
}

func createApkWithDex(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	w, err := zw.Create("classes.dex")
	if err != nil {
		return err
	}
	w.Write([]byte("dex content"))
	return zw.Close()
}

func TestRun(t *testing.T) {
	tempDir := must2(os.MkdirTemp("", "generate_bucket_test"))
	defer os.RemoveAll(tempDir)

	hostRoot := filepath.Join(tempDir, "host_root")
	must(os.MkdirAll(filepath.Join(hostRoot, "system/app/MyApp"), 0755))
	must(os.MkdirAll(filepath.Join(hostRoot, "system/etc/classpaths"), 0755))
	must(os.MkdirAll(filepath.Join(hostRoot, "system/framework/arm64"), 0755))

	// Mock build.prop
	buildProp := `ro.product.cpu.abilist=arm64-v8a
ro.product.cpu.abilist64=arm64-v8a
ro.build.version.sdk=34
ro.build.version.codename=REL
ro.build.version.known_codenames=REL
ro.bionic.arch=arm64-v8a
`
	must(os.WriteFile(filepath.Join(hostRoot, "system/build.prop"), []byte(buildProp), 0644))

	// Mock bootclasspath.pb
	must(os.WriteFile(filepath.Join(hostRoot, "system/etc/classpaths/bootclasspath.pb"), []byte("pb content"), 0644))

	// Mock boot.art
	must(os.WriteFile(filepath.Join(hostRoot, "system/framework/arm64/boot.art"), []byte("art content"), 0644))

	// Mock APK
	must(createApkWithDex(filepath.Join(hostRoot, "system/app/MyApp/MyApp.apk")))

	// Mock tools
	derivePath := filepath.Join(tempDir, "derive_classpath")
	must(os.WriteFile(derivePath, []byte("#!/bin/bash\necho \"export DEX2OATBOOTCLASSPATH /system/framework/core-oj.jar\"\necho \"export BOOTCLASSPATH /system/framework/core-oj.jar\"\n"), 0755))

	aapt2Path := filepath.Join(tempDir, "aapt2")
	must(os.WriteFile(aapt2Path, []byte("#!/bin/bash\necho \"targetSdkVersion:'34'\"\n"), 0755))

	cfg := config{
		Partition:           "system",
		NumBuckets:          4,
		OutDir:              filepath.Join(tempDir, "out"),
		Threads:             1,
		DeriveClasspathPath: derivePath,
		Aapt2Path:           aapt2Path,
	}

	fs := &mockFs{hostRoot: hostRoot}

	if err := run(fs, cfg, tempDir); err != nil {
		t.Fatalf("run failed: %v", err)
	}

	// Verify output
	outFiles := must2(os.ReadDir(cfg.OutDir))
	if len(outFiles) != 5 { // 4 buckets + 1 dexopt bucket
		t.Errorf("expected 5 outputs but was %d", len(outFiles))
	}

	var foundManifest bool
	for _, f := range outFiles {
		if !strings.HasSuffix(f.Name(), ".zip") {
			continue
		}

		zipPath := filepath.Join(cfg.OutDir, f.Name())
		r, err := zip.OpenReader(zipPath)
		if err != nil {
			t.Fatalf("failed to open generated zip %s: %v", f.Name(), err)
		}

		for _, zf := range r.File {
			if zf.Name == "commands.json" {
				foundManifest = true
				rc := must2(zf.Open())
				data := must2(io.ReadAll(rc))
				rc.Close()

				var manifest manifest
				if err := json.Unmarshal(data, &manifest); err != nil {
					t.Fatalf("failed to parse commands.json: %v", err)
				}

				if len(manifest.Commands) == 0 {
					continue // Empty buckets are fine, but let's check the populated one
				}

				cmd := manifest.Commands[0]
				argsStr := strings.Join(cmd.Args, " ")

				if !strings.Contains(argsStr, "--dex-file=apps/MyApp/base.apk") {
					t.Errorf("missing expected --dex-file argument in manifest: %s", argsStr)
				}
				if !strings.Contains(argsStr, "--instruction-set=arm64") {
					t.Errorf("missing expected --instruction-set argument in manifest: %s", argsStr)
				}
				if !strings.Contains(argsStr, "--compiler-filter=verify") {
					t.Errorf("missing expected --compiler-filter=verify in manifest: %s", argsStr)
				}
			}
		}
		r.Close()
	}

	if !foundManifest {
		t.Errorf("failed to find any commands.json in generated buckets")
	}
}

func TestRun_PullError(t *testing.T) {
	tempDir := must2(os.MkdirTemp("", "generate_bucket_test_neg"))
	defer os.RemoveAll(tempDir)

	hostRoot := filepath.Join(tempDir, "host_root")

	// Create the minimum scaffolding for NewContext to pass
	must(os.MkdirAll(filepath.Join(hostRoot, "system/app/MyApp"), 0755))
	must(os.MkdirAll(filepath.Join(hostRoot, "system/etc/classpaths"), 0755))
	must(os.MkdirAll(filepath.Join(hostRoot, "system/framework/arm64"), 0755))
	must(os.WriteFile(filepath.Join(hostRoot, "system/build.prop"), []byte("ro.product.cpu.abilist=arm64-v8a\nro.product.cpu.abilist64=arm64-v8a\nro.build.version.sdk=34"), 0644))
	must(os.WriteFile(filepath.Join(hostRoot, "system/etc/classpaths/bootclasspath.pb"), []byte("pb"), 0644))
	must(os.WriteFile(filepath.Join(hostRoot, "system/framework/arm64/boot.art"), []byte("art"), 0644))

	// Create a dummy APK so it gets bucketed
	must(createApkWithDex(filepath.Join(hostRoot, "system/app/MyApp/MyApp.apk")))

	// Create a broken mock FS that will fail ONLY when pulling the APK
	brokenFs := &mockFs{
		hostRoot:   hostRoot,
		failOnApks: true,
	}

	derivePath := filepath.Join(tempDir, "derive_classpath")
	must(os.WriteFile(derivePath, []byte("#!/bin/bash\n"), 0755))

	cfg := config{
		Partition:           "system",
		NumBuckets:          1,
		OutDir:              filepath.Join(tempDir, "out"),
		Threads:             1,
		DeriveClasspathPath: derivePath,
		Aapt2Path:           "/bin/true",
	}

	// This should fail gracefully and return the error from the goroutine
	err := run(brokenFs, cfg, tempDir)
	if err == nil {
		t.Fatalf("expected run() to fail when file pulling fails, but it succeeded")
	}
	if !strings.Contains(err.Error(), "simulated pull failure") {
		t.Errorf("expected pull error, got: %v", err)
	}
}

func TestRun_WithBootconfig(t *testing.T) {
	tempDir := must2(os.MkdirTemp("", "generate_bucket_test_bootconfig"))
	defer os.RemoveAll(tempDir)

	hostRoot := filepath.Join(tempDir, "host_root")
	must(os.MkdirAll(filepath.Join(hostRoot, "system/app/MyApp"), 0755))
	must(os.MkdirAll(filepath.Join(hostRoot, "system/etc/classpaths"), 0755))
	must(os.MkdirAll(filepath.Join(hostRoot, "system/framework/arm64"), 0755))
	must(os.MkdirAll(filepath.Join(hostRoot, "product/etc"), 0755))

	// Mock build.prop with unresolved import
	buildProp := `ro.product.cpu.abilist=arm64-v8a
ro.product.cpu.abilist64=arm64-v8a
ro.build.version.sdk=34
ro.build.version.codename=REL
ro.build.version.known_codenames=REL
ro.bionic.arch=arm64-v8a
import /product/etc/build_${ro.boot.hardware}.prop
`
	must(os.WriteFile(filepath.Join(hostRoot, "system/build.prop"), []byte(buildProp), 0644))

	// Mock the imported prop file
	must(os.WriteFile(filepath.Join(hostRoot, "product/etc/build_generic_hardware.prop"), []byte("ro.product.device=generic_device"), 0644))

	// Mock bootclasspath.pb
	must(os.WriteFile(filepath.Join(hostRoot, "system/etc/classpaths/bootclasspath.pb"), []byte("pb content"), 0644))

	// Mock boot.art etc.
	must(os.WriteFile(filepath.Join(hostRoot, "system/framework/arm64/boot.art"), []byte("art content"), 0644))

	// Mock APK
	must(createApkWithDex(filepath.Join(hostRoot, "system/app/MyApp/MyApp.apk")))

	// Mock tools
	derivePath := filepath.Join(tempDir, "derive_classpath")
	must(os.WriteFile(derivePath, []byte("#!/bin/bash\necho \"export DEX2OATBOOTCLASSPATH /system/framework/core-oj.jar\"\necho \"export BOOTCLASSPATH /system/framework/core-oj.jar\"\n"), 0755))

	aapt2Path := filepath.Join(tempDir, "aapt2")
	must(os.WriteFile(aapt2Path, []byte("#!/bin/bash\necho \"targetSdkVersion:'34'\"\n"), 0755))

	cfg := config{
		Partition:           "system",
		NumBuckets:          1,
		OutDir:              filepath.Join(tempDir, "out"),
		Threads:             1,
		DeriveClasspathPath: derivePath,
		Aapt2Path:           aapt2Path,
		Bootconfig:          `androidboot.hardware="generic_hardware"`,
	}

	fs := &mockFs{hostRoot: hostRoot}

	if err := run(fs, cfg, tempDir); err != nil {
		t.Fatalf("run failed: %v", err)
	}

	// Verify output
	outFiles := must2(os.ReadDir(cfg.OutDir))
	if len(outFiles) != 2 { // 1 bucket + 1 dexopt bucket
		t.Errorf("expected 2 outputs but was %d", len(outFiles))
	}
}

func TestRun_WithDefaultCompilerFilter(t *testing.T) {
	tempDir := must2(os.MkdirTemp("", "generate_bucket_test_filter"))
	defer os.RemoveAll(tempDir)

	hostRoot := filepath.Join(tempDir, "host_root")
	must(os.MkdirAll(filepath.Join(hostRoot, "system/app/MyApp"), 0755))
	must(os.MkdirAll(filepath.Join(hostRoot, "system/etc/classpaths"), 0755))
	must(os.MkdirAll(filepath.Join(hostRoot, "system/framework/arm64"), 0755))

	buildProp := `ro.product.cpu.abilist=arm64-v8a
ro.product.cpu.abilist64=arm64-v8a
ro.build.version.sdk=34
ro.build.version.codename=REL
ro.build.version.known_codenames=REL
ro.bionic.arch=arm64-v8a
`
	must(os.WriteFile(filepath.Join(hostRoot, "system/build.prop"), []byte(buildProp), 0644))
	must(os.WriteFile(filepath.Join(hostRoot, "system/etc/classpaths/bootclasspath.pb"), []byte("pb content"), 0644))
	must(os.WriteFile(filepath.Join(hostRoot, "system/framework/arm64/boot.art"), []byte("art content"), 0644))
	must(createApkWithDex(filepath.Join(hostRoot, "system/app/MyApp/MyApp.apk")))

	derivePath := filepath.Join(tempDir, "derive_classpath")
	must(os.WriteFile(derivePath, []byte("#!/bin/bash\necho \"export DEX2OATBOOTCLASSPATH /system/framework/core-oj.jar\"\necho \"export BOOTCLASSPATH /system/framework/core-oj.jar\"\n"), 0755))

	aapt2Path := filepath.Join(tempDir, "aapt2")
	must(os.WriteFile(aapt2Path, []byte("#!/bin/bash\necho \"targetSdkVersion:'34'\"\n"), 0755))

	cfg := config{
		Partition:             "system",
		NumBuckets:            1,
		OutDir:                filepath.Join(tempDir, "out"),
		Threads:               1,
		DeriveClasspathPath:   derivePath,
		Aapt2Path:             aapt2Path,
		DefaultCompilerFilter: "speed",
	}

	fs := &mockFs{hostRoot: hostRoot}

	if err := run(fs, cfg, tempDir); err != nil {
		t.Fatalf("run failed: %v", err)
	}

	outFiles := must2(os.ReadDir(cfg.OutDir))
	var foundManifest bool
	for _, f := range outFiles {
		if !strings.HasSuffix(f.Name(), ".zip") {
			continue
		}

		zipPath := filepath.Join(cfg.OutDir, f.Name())
		r, err := zip.OpenReader(zipPath)
		if err != nil {
			t.Fatalf("failed to open generated zip %s: %v", f.Name(), err)
		}

		for _, zf := range r.File {
			if zf.Name == "commands.json" {
				foundManifest = true
				rc := must2(zf.Open())
				data := must2(io.ReadAll(rc))
				rc.Close()

				var manifest manifest
				if err := json.Unmarshal(data, &manifest); err != nil {
					t.Fatalf("failed to parse commands.json: %v", err)
				}

				if len(manifest.Commands) == 0 {
					continue
				}

				cmd := manifest.Commands[0]
				argsStr := strings.Join(cmd.Args, " ")

				if !strings.Contains(argsStr, "--compiler-filter=speed") {
					t.Errorf("missing expected --compiler-filter=speed in manifest: %s", argsStr)
				}
			}
		}
		r.Close()
	}

	if !foundManifest {
		t.Errorf("failed to find any commands.json in generated buckets")
	}
}
