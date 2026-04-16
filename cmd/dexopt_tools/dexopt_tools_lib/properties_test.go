package dexopt_tools_lib

import (
	"os"
	"path/filepath"
	"testing"
)

type mockFsForProps struct {
	files    map[string]string
	hostRoot string
}

func (m *mockFsForProps) PullFiles(devicePaths []DevicePath) ([]HostPath, error) {
	var res []HostPath
	for _, p := range devicePaths {
		hostPath := m.GetFileOnHost(p)
		if content, ok := m.files[p.String()]; ok {
			os.MkdirAll(hostPath.Dir().String(), 0755)
			os.WriteFile(hostPath.String(), []byte(content), 0644)
		} else {
			return nil, os.ErrNotExist
		}
		res = append(res, hostPath)
	}
	return res, nil
}

func (m *mockFsForProps) GetFileOnHost(devicePath DevicePath) HostPath {
	return HostPath(filepath.Join(m.hostRoot, devicePath.String()))
}

func (m *mockFsForProps) ListDir(devicePath DevicePath, dirsOnly bool) ([]DevicePath, error) {
	return nil, nil
}

func (m *mockFsForProps) Exists(devicePath DevicePath) (bool, error) {
	_, ok := m.files[devicePath.String()]
	return ok, nil
}

func (m *mockFsForProps) Cleanup() error {
	return nil
}

func TestLoadProperties(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "prop_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	fs := &mockFsForProps{
		hostRoot: tempDir,
		files: map[string]string{
			"/system/build.prop": `
ro.product.cpu.abilist=arm64-v8a,armeabi-v7a
ro.build.version.sdk=34
import /vendor/build.prop
import /product/build.prop? *
`,
			"/vendor/build.prop": `
ro.vendor.build.version.sdk=34
`,
			"/product/build.prop": `
ro.product.build.version.sdk=34
`,
		},
	}

	props, err := loadProperties(fs)
	if err != nil {
		t.Fatalf("loadProperties failed: %v", err)
	}

	if props["ro.product.cpu.abilist"] != "arm64-v8a,armeabi-v7a" {
		t.Errorf("expected arm64-v8a,armeabi-v7a, got %v", props["ro.product.cpu.abilist"])
	}
	if props["ro.build.version.sdk"] != "34" {
		t.Errorf("expected 34, got %v", props["ro.build.version.sdk"])
	}
	if props["ro.vendor.build.version.sdk"] != "34" {
		t.Errorf("expected 34, got %v", props["ro.vendor.build.version.sdk"])
	}
}

func TestCheckFilter(t *testing.T) {
	if !checkFilter("ro.build.version.sdk", "") {
		t.Errorf("expected true for empty filter")
	}
	if !checkFilter("ro.build.version.sdk", "ro.build.version.sdk") {
		t.Errorf("expected true for exact match")
	}
	if !checkFilter("ro.build.version.sdk", "ro.build.version.*") {
		t.Errorf("expected true for prefix match")
	}
	if checkFilter("ro.build.version.sdk", "ro.product.*") {
		t.Errorf("expected false for mismatch prefix")
	}
}

func TestResolveImportPath(t *testing.T) {
	props := map[string]string{
		"ro.build.version.sdk": "34",
	}
	path, err := resolveImportPath("/vendor/etc/build_${ro.build.version.sdk}.prop", props)
	if err != nil {
		t.Fatal(err)
	}
	if path != "/vendor/etc/build_34.prop" {
		t.Errorf("expected /vendor/etc/build_34.prop, got %v", path)
	}
}

func TestInitRoCpuAbilist(t *testing.T) {
	props := map[string]string{
		"ro.vendor.product.cpu.abilist32": "armeabi-v7a",
		"ro.vendor.product.cpu.abilist64": "arm64-v8a",
	}
	initRoCpuAbilist(props)

	if props["ro.product.cpu.abilist"] != "arm64-v8a,armeabi-v7a" {
		t.Errorf("expected arm64-v8a,armeabi-v7a, got %v", props["ro.product.cpu.abilist"])
	}
}
