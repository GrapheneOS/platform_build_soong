package filesystem

import (
	"reflect"
	"testing"

	"android/soong/android"
)

func TestGetProjectPath(t *testing.T) {
	allowedProjects := map[string]bool{
		"art":                                    true,
		"bionic":                                 true,
		"frameworks/base":                        true,
		"vendor/google/modules/AdServicesGoogle": true,
	}

	testCases := []struct {
		moduleDir string
		expected  string
	}{
		{"art", "art"},
		{"art/runtime", "art"},
		{"artificially_named_dir", ""},
		{"art-extension", ""},
		{"bionic/libc", "bionic"},
		{"frameworks/base/cmds/app_process", "frameworks/base"},
		{"frameworks/base_extension", ""},
		{"vendor/google/modules/AdServicesGoogle/apk", "vendor/google/modules/AdServicesGoogle"},
		{"vendor/google/modules/AdServicesGoogleOther", ""},
		{"vendor/google/unallowed/module", ""},
		{"unknown/project", ""},
	}

	for _, tc := range testCases {
		actual := getProjectPath(tc.moduleDir, allowedProjects)
		if actual != tc.expected {
			t.Errorf("getProjectPath(%q) = %q; want %q", tc.moduleDir, actual, tc.expected)
		}
	}
}

func TestSourceGroupModule(t *testing.T) {
	bp := `
		source_group_defaults {
			name: "base_group_defaults",
			projects: [
				"art",
				"bionic",
			],
		}

		source_group {
			name: "custom_group",
			group_name: "ssi",
			defaults: ["base_group_defaults"],
			projects: [
				"frameworks/base",
			],
		}
	`

	result := android.GroupFixturePreparers(
		prepareForTestWithSourceGroup,
	).RunTestWithBp(t, bp)

	mod := result.ModuleForTests(t, "custom_group", "").Module()
	info, ok := android.OtherModuleProvider(result.TestContext, mod, sourceGroupInfoProvider)
	if !ok {
		t.Fatalf("expected sourceGroupInfoProvider to be published on custom_group")
	}

	if info.groupName != "ssi" {
		t.Errorf("expected groupName 'ssi', got %q", info.groupName)
	}

	expectedProjects := []string{"art", "bionic", "frameworks/base"}
	if !reflect.DeepEqual(info.projects, expectedProjects) {
		t.Errorf("expected projects %v, got %v", expectedProjects, info.projects)
	}
}

var prepareForTestWithSourceGroup = android.GroupFixturePreparers(
	android.PrepareForTestWithDefaults,
	android.FixtureRegisterWithContext(registerSourceGroupComponents),
)
