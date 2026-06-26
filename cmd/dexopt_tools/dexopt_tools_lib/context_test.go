package dexopt_tools_lib

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type mockFsForContext struct {
	files    map[string]string
	hostRoot string
	dirs     map[string][]string
}

func (m *mockFsForContext) PullFiles(devicePaths []DevicePath) ([]HostPath, error) {
	var res []HostPath
	for _, p := range devicePaths {
		hostPath := m.GetFileOnHost(p)
		if content, ok := m.files[p.String()]; ok {
			if err := os.MkdirAll(hostPath.Dir().String(), 0755); err != nil {
				panic(fmt.Sprintf("MkdirAll failed for %s: %v", hostPath.Dir(), err))
			}
			if err := os.WriteFile(hostPath.String(), []byte(content), 0644); err != nil {
				panic(fmt.Sprintf("WriteFile failed for %s: %v", hostPath, err))
			}
		} else {
			return nil, os.ErrNotExist
		}
		res = append(res, hostPath)
	}
	return res, nil
}

func (m *mockFsForContext) GetFileOnHost(devicePath DevicePath) HostPath {
	return HostPath(filepath.Join(m.hostRoot, devicePath.String()))
}

func (m *mockFsForContext) ListDir(devicePath DevicePath, dirsOnly bool) ([]DevicePath, error) {
	if entries, ok := m.dirs[devicePath.String()]; ok {
		var res []DevicePath
		for _, e := range entries {
			res = append(res, DevicePath(filepath.Join(devicePath.String(), e)))
		}
		return res, nil
	}
	return nil, nil
}

func (m *mockFsForContext) Exists(devicePath DevicePath) (bool, error) {
	_, ok := m.files[devicePath.String()]
	if !ok {
		_, ok = m.dirs[devicePath.String()]
	}
	return ok, nil
}

func TestGetInstructionSet(t *testing.T) {
	ctx := Context{
		Properties: map[string]string{
			"ro.product.cpu.abilist": "arm64-v8a,armeabi-v7a",
		},
	}
	if isa := ctx.GetInstructionSet(); isa != "arm64" {
		t.Errorf("expected arm64, got %v", isa)
	}

	ctx.Properties["ro.product.cpu.abilist"] = "x86_64,x86"
	if isa := ctx.GetInstructionSet(); isa != "x86_64" {
		t.Errorf("expected x86_64, got %v", isa)
	}
}

func TestInitSharedLibraries(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "context_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	fs := &mockFsForContext{
		hostRoot: tempDir,
		dirs: map[string][]string{
			"/apex":                   {},
			"/system/etc/permissions": {"platform.xml"},
			"/vendor/etc/permissions": {"vendor.xml"},
		},
		files: map[string]string{
			"/system/etc/permissions/platform.xml": `
<permissions>
    <library name="android.test.base" file="/system/framework/android.test.base.jar" />
</permissions>`,
			"/vendor/etc/permissions/vendor.xml": `
<permissions>
    <library name="vendor.lib" file="/vendor/framework/vendor.lib.jar" dependency="android.test.base" />
</permissions>`,
			"/system/framework/android.test.base.jar": "jar_content",
			"/vendor/framework/vendor.lib.jar":        "jar_content",
		},
	}

	ctx := Context{
		Fs:         fs,
		Properties: map[string]string{},
	}

	libs, err := ctx.InitSharedLibraries()
	if err != nil {
		t.Fatalf("InitSharedLibraries failed: %v", err)
	}

	if len(libs) != 2 {
		t.Errorf("expected 2 libraries, got %v", len(libs))
	}

	lib1 := libs["android.test.base"]
	if lib1 == nil || lib1.Path != "/system/framework/android.test.base.jar" {
		t.Errorf("unexpected lib1: %v", lib1)
	}

	lib2 := libs["vendor.lib"]
	if lib2 == nil || lib2.Path != "/vendor/framework/vendor.lib.jar" || !reflect.DeepEqual(lib2.Deps, []string{"android.test.base"}) {
		t.Errorf("unexpected lib2: %v", lib2)
	}
}

func TestInitClasspaths(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "context_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	derivePath := filepath.Join(tempDir, "derive_classpath")
	deriveContent := `#!/bin/bash
echo "export DEX2OATBOOTCLASSPATH /system/framework/core-oj.jar"
echo "export BOOTCLASSPATH /system/framework/core-oj.jar:/system/framework/core-libart.jar"
`
	os.WriteFile(derivePath, []byte(deriveContent), 0755)

	fs := &mockFsForContext{
		hostRoot: tempDir,
		dirs: map[string][]string{
			"/apex": {},
		},
		files: map[string]string{
			"/system/etc/classpaths/bootclasspath.pb": "pb content",
			"/system/framework/core-oj.jar":           "jar",
			"/system/framework/core-libart.jar":       "jar",
		},
	}

	ctx := Context{
		Fs: fs,
		ToolPaths: map[string]ToolPath{
			"derive_classpath": ToolPath(derivePath),
		},
		Properties: map[string]string{
			"ro.build.version.sdk": "34",
		},
	}

	classpaths, err := ctx.InitClasspaths()
	if err != nil {
		t.Fatalf("InitClasspaths failed: %v", err)
	}

	if !reflect.DeepEqual(classpaths["DEX2OATBOOTCLASSPATH"], []DevicePath{"/system/framework/core-oj.jar"}) {
		t.Errorf("unexpected DEX2OATBOOTCLASSPATH: %v", classpaths["DEX2OATBOOTCLASSPATH"])
	}

	if !reflect.DeepEqual(classpaths["BOOTCLASSPATH"], []DevicePath{"/system/framework/core-oj.jar", "/system/framework/core-libart.jar"}) {
		t.Errorf("unexpected BOOTCLASSPATH: %v", classpaths["BOOTCLASSPATH"])
	}
}

func TestInitSharedLibraries_MissingJar(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "context_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	fs := &mockFsForContext{
		hostRoot: tempDir,
		dirs: map[string][]string{
			"/apex":                   {},
			"/system/etc/permissions": {"platform.xml"},
			"/vendor/etc/permissions": {"vendor.xml"},
		},
		files: map[string]string{
			"/system/etc/permissions/platform.xml": `
<permissions>
    <library name="android.test.base" file="/system/framework/android.test.base.jar" />
</permissions>`,
			"/vendor/etc/permissions/vendor.xml": `
<permissions>
    <library name="vendor.lib" file="/vendor/framework/vendor.lib.jar" dependency="android.test.base" />
</permissions>`,
			"/system/framework/android.test.base.jar": "jar_content",
			// "/vendor/framework/vendor.lib.jar" is missing!
		},
	}

	ctx := Context{
		Fs:         fs,
		Properties: map[string]string{},
	}

	libs, err := ctx.InitSharedLibraries()
	if err != nil {
		t.Fatalf("InitSharedLibraries failed: %v", err)
	}

	if len(libs) != 1 {
		t.Errorf("expected 1 library (vendor.lib should be filtered out), got %v", len(libs))
	}

	if libs["android.test.base"] == nil {
		t.Errorf("expected android.test.base to be present")
	}

	if libs["vendor.lib"] != nil {
		t.Errorf("expected vendor.lib to be absent")
	}
}
