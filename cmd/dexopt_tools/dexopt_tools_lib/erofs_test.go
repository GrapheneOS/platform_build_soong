package dexopt_tools_lib

import (
	"testing"
)

func TestIsPrefetchTarget(t *testing.T) {
	tests := []struct {
		devicePath string
		expected   bool
	}{
		{"/system/app", true},
		{"/system/app/MyApp/MyApp.apk", true},
		{"/system/priv-app", true},
		{"/system/framework", true},
		{"/system/etc/permissions", true},
		{"/system/etc/classpaths", true},
		{"/system/etc/dexpreopt_exclude.txt", true},
		{"/system/etc/other", false},
		{"/vendor/app", true},
		{"/apex/com.android.art/javalib", true},
		{"/apex/com.android.art/etc/permissions", true},
		{"/apex/com.android.art/bin", false},
		{"/system_ext/app", true},
		{"/product/framework", true},
		{"/odm/etc/permissions", true},
		{"/data/app", false}, // Not a standard prefetch partition
	}

	for _, tt := range tests {
		t.Run(tt.devicePath, func(t *testing.T) {
			if res := isPrefetchTarget(tt.devicePath); res != tt.expected {
				t.Errorf("isPrefetchTarget(%q) = %v, expected %v", tt.devicePath, res, tt.expected)
			}
		})
	}
}

func TestGetImgAndInternalPath(t *testing.T) {
	fs := &ErofsFilesystem{
		PartitionImgs: map[string]HostPath{
			"/":           "system.img",
			"/system":     "system.img",
			"/system_ext": "system_ext.img",
			"/vendor":     "vendor.img",
		},
		Apexes: map[string]HostPath{
			"com.android.art": "art.img",
		},
	}

	tests := []struct {
		devicePath   string
		expectedImg  HostPath
		expectedPath string
	}{
		{"/system/app/MyApp.apk", "system.img", "/system/app/MyApp.apk"},
		{"/system_ext/app/MyApp.apk", "system_ext.img", "/app/MyApp.apk"},
		{"/vendor/etc/vintf", "vendor.img", "/etc/vintf"},
		{"/apex/com.android.art/javalib/core-oj.jar", "art.img", "/javalib/core-oj.jar"},
		{"/data/local/tmp", "system.img", "/data/local/tmp"}, // Fallback to root (/)
		{"/vendor", "vendor.img", "/"},
	}

	for _, tt := range tests {
		t.Run(tt.devicePath, func(t *testing.T) {
			img, path := fs.getImgAndInternalPath(DevicePath(tt.devicePath))
			if img != tt.expectedImg || path != tt.expectedPath {
				t.Errorf("getImgAndInternalPath(%q) = (%q, %q), expected (%q, %q)",
					tt.devicePath, img, path, tt.expectedImg, tt.expectedPath)
			}
		})
	}
}
