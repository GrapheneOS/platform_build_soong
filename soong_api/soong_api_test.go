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

package soong_api

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"android/soong/android"
	"android/soong/apex"
	"android/soong/etc"
	"android/soong/kernel"
)

func TestSoongApiModuleRecordDirectSourcesAndModuleDepsSerialization(t *testing.T) {
	tests := []struct {
		name               string
		record             SoongApiModuleRecord
		expectedSrcFiles   string // substring to check in serialized output for src_files
		expectedModuleDeps string // substring to check in serialized output for src_module_deps
		mustOmitSrcFiles   bool   // if true, "src_files" must not be present in JSON
		mustOmitModuleDeps bool   // if true, "src_module_deps" must not be present in JSON
	}{
		{
			name: "empty_fields_omitted",
			record: SoongApiModuleRecord{
				Name: "my-lib",
				Type: "java_library",
			},
			mustOmitSrcFiles:   true,
			mustOmitModuleDeps: true,
		},
		{
			name: "nil_fields_omitted",
			record: SoongApiModuleRecord{
				Name:          "my-lib",
				Type:          "java_library",
				SrcFiles:      nil,
				SrcModuleDeps: nil,
			},
			mustOmitSrcFiles:   true,
			mustOmitModuleDeps: true,
		},
		{
			name: "with_populated_fields_serialized",
			record: SoongApiModuleRecord{
				Name:          "my-lib",
				Type:          "java_library",
				SrcFiles:      []string{"src/a.java", "src/b.java"},
				SrcModuleDeps: []string{"my-filegroup", "my-genrule"},
			},
			expectedSrcFiles:   `"src_files":["src/a.java","src/b.java"]`,
			expectedModuleDeps: `"src_module_deps":["my-filegroup","my-genrule"]`,
			mustOmitSrcFiles:   false,
			mustOmitModuleDeps: false,
		},
		{
			name: "python_module_with_populated_fields_serialized",
			record: SoongApiModuleRecord{
				Name:          "my_py_lib",
				Type:          "python_library",
				SrcFiles:      []string{"a/b/c.py", "a/b/d.py"},
				SrcModuleDeps: []string{"py_filegroup", "py_genrule"},
			},
			expectedSrcFiles:   `"src_files":["a/b/c.py","a/b/d.py"]`,
			expectedModuleDeps: `"src_module_deps":["py_filegroup","py_genrule"]`,
			mustOmitSrcFiles:   false,
			mustOmitModuleDeps: false,
		},
		{
			name: "cc_module_with_populated_fields_serialized",
			record: SoongApiModuleRecord{
				Name:          "libc",
				Type:          "cc_library",
				SrcFiles:      []string{"bionic/libc/a.cpp", "bionic/libc/b.cpp"},
				SrcModuleDeps: []string{"libc_sources", "libc_genrule"},
			},
			expectedSrcFiles:   `"src_files":["bionic/libc/a.cpp","bionic/libc/b.cpp"]`,
			expectedModuleDeps: `"src_module_deps":["libc_sources","libc_genrule"]`,
			mustOmitSrcFiles:   false,
			mustOmitModuleDeps: false,
		},
		{
			name: "prebuilt_firmware_module_with_populated_fields_serialized",
			record: SoongApiModuleRecord{
				Name:          "edgetpu-rio.fw",
				Type:          "prebuilt_firmware",
				SrcModuleDeps: []string{"edgetpu_firmware_rio_src"},
			},
			expectedModuleDeps: `"src_module_deps":["edgetpu_firmware_rio_src"]`,
			mustOmitSrcFiles:   true,
			mustOmitModuleDeps: false,
		},
		{
			name: "filegroup_module_with_populated_fields_serialized",
			record: SoongApiModuleRecord{
				Name:     "my-filegroup",
				Type:     "filegroup",
				SrcFiles: []string{"src/Bar.java", "src/Baz.java"},
			},
			expectedSrcFiles:   `"src_files":["src/Bar.java","src/Baz.java"]`,
			mustOmitSrcFiles:   false,
			mustOmitModuleDeps: true,
		},
		{
			name: "genrule_module_with_populated_fields_serialized",
			record: SoongApiModuleRecord{
				Name:     "my-genrule",
				Type:     "genrule",
				SrcFiles: []string{"src/Input.java"},
			},
			expectedSrcFiles:   `"src_files":["src/Input.java"]`,
			mustOmitSrcFiles:   false,
			mustOmitModuleDeps: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.record)
			if err != nil {
				t.Fatalf("failed to marshal record: %v", err)
			}

			jsonStr := string(data)

			if tc.mustOmitSrcFiles {
				if strings.Contains(jsonStr, "src_files") {
					t.Errorf("expected 'src_files' to be omitted, but got: %s", jsonStr)
				}
			} else {
				if !strings.Contains(jsonStr, tc.expectedSrcFiles) {
					t.Errorf("expected JSON to contain %q, but got: %s", tc.expectedSrcFiles, jsonStr)
				}
			}

			if tc.mustOmitModuleDeps {
				if strings.Contains(jsonStr, "src_module_deps") {
					t.Errorf("expected 'src_module_deps' to be omitted, but got: %s", jsonStr)
				}
			} else {
				if !strings.Contains(jsonStr, tc.expectedModuleDeps) {
					t.Errorf("expected JSON to contain %q, but got: %s", tc.expectedModuleDeps, jsonStr)
				}
			}

			// Test deserialization round-trip if any of them are populated
			if !tc.mustOmitSrcFiles || !tc.mustOmitModuleDeps {
				var decoded SoongApiModuleRecord
				if err := json.Unmarshal(data, &decoded); err != nil {
					t.Fatalf("failed to unmarshal record: %v", err)
				}

				if !reflect.DeepEqual(tc.record.SrcFiles, decoded.SrcFiles) {
					t.Errorf("SrcFiles round-trip failed: expected %v, got %v", tc.record.SrcFiles, decoded.SrcFiles)
				}
				if !reflect.DeepEqual(tc.record.SrcModuleDeps, decoded.SrcModuleDeps) {
					t.Errorf("SrcModuleDeps round-trip failed: expected %v, got %v", tc.record.SrcModuleDeps, decoded.SrcModuleDeps)
				}
			}
		})
	}
}

func TestSoongApiModuleRecordOverrideFieldsSerialization(t *testing.T) {
	tests := []struct {
		name                    string
		record                  SoongApiModuleRecord
		expectedOverridesModule string // substring to check in serialized output for overrides_module
		expectedOverriddenBy    string // substring to check in serialized output for overridden_by
		mustOmitOverridesModule bool   // if true, "overrides_module" must not be present in JSON
		mustOmitOverriddenBy    bool   // if true, "overridden_by" must not be present in JSON
	}{
		{
			name: "empty_fields_omitted",
			record: SoongApiModuleRecord{
				Name: "my-lib",
				Type: "java_library",
			},
			mustOmitOverridesModule: true,
			mustOmitOverriddenBy:    true,
		},
		{
			name: "with_populated_fields_serialized",
			record: SoongApiModuleRecord{
				Name:            "BrowserGoogle",
				Type:            "override_android_app",
				OverridesModule: "Browser2",
			},
			expectedOverridesModule: `"overrides_module":"Browser2"`,
			mustOmitOverridesModule: false,
			mustOmitOverriddenBy:    true,
		},
		{
			name: "with_overridden_by_populated_fields_serialized",
			record: SoongApiModuleRecord{
				Name:         "Browser2",
				Type:         "android_app",
				OverriddenBy: "BrowserGoogle",
			},
			expectedOverriddenBy:    `"overridden_by":"BrowserGoogle"`,
			mustOmitOverridesModule: true,
			mustOmitOverriddenBy:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.record)
			if err != nil {
				t.Fatalf("failed to marshal record: %v", err)
			}

			jsonStr := string(data)

			if tc.mustOmitOverridesModule {
				if strings.Contains(jsonStr, "overrides_module") {
					t.Errorf("expected 'overrides_module' to be omitted, but got: %s", jsonStr)
				}
			} else {
				if !strings.Contains(jsonStr, tc.expectedOverridesModule) {
					t.Errorf("expected JSON to contain %q, but got: %s", tc.expectedOverridesModule, jsonStr)
				}
			}

			if tc.mustOmitOverriddenBy {
				if strings.Contains(jsonStr, "overridden_by") {
					t.Errorf("expected 'overridden_by' to be omitted, but got: %s", jsonStr)
				}
			} else {
				if !strings.Contains(jsonStr, tc.expectedOverriddenBy) {
					t.Errorf("expected JSON to contain %q, but got: %s", tc.expectedOverriddenBy, jsonStr)
				}
			}

			// Test deserialization round-trip
			var decoded SoongApiModuleRecord
			if err := json.Unmarshal(data, &decoded); err != nil {
				t.Fatalf("failed to unmarshal record: %v", err)
			}

			if tc.record.OverridesModule != decoded.OverridesModule {
				t.Errorf("OverridesModule round-trip failed: expected %q, got %q", tc.record.OverridesModule, decoded.OverridesModule)
			}
			if tc.record.OverriddenBy != decoded.OverriddenBy {
				t.Errorf("OverriddenBy round-trip failed: expected %q, got %q", tc.record.OverriddenBy, decoded.OverriddenBy)
			}
		})
	}
}

type mockPrebuiltModuleProperties struct {
	Srcs []string `android:"path"`
}

type mockPrebuiltModule struct {
	android.ModuleBase
	properties mockPrebuiltModuleProperties
}

func (m *mockPrebuiltModule) GenerateAndroidBuildActions(ctx android.ModuleContext) {
	android.SetProvider(ctx, android.PrebuiltSourceInfoProvider, android.PrebuiltSourceInfo{
		Srcs: android.PathsForModuleSrc(ctx, m.properties.Srcs),
	})
}

func mockPrebuiltModuleFactory() android.Module {
	m := &mockPrebuiltModule{}
	m.AddProperties(&m.properties)
	android.InitAndroidModule(m)
	return m
}

func TestSoongApiPrebuiltMetadataCollection(t *testing.T) {
	result := android.GroupFixturePreparers(
		android.PrepareForTestWithArchMutator,
		android.PrepareForTestWithPrebuilts,
		etc.PrepareForTestWithPrebuiltEtc,
		apex.PrepareForTestWithApexBuildComponents,
		kernel.PrepareForTestWithPrebuiltKernelModules,
		android.FixtureRegisterWithContext(func(ctx android.RegistrationContext) {
			ctx.RegisterModuleType("prebuilt_build_tool", android.NewPrebuiltBuildTool)
		}),
		android.FixtureMergeMockFs(android.MockFS{
			"foo.conf":     nil,
			"my_apex.apex": nil,
			"module.ko":    nil,
			"tool.sh":      nil,
		}),
	).RunTestWithBp(t, `
		prebuilt_etc {
			name: "foo.conf",
			src: "foo.conf",
		}
		prebuilt_apex {
			name: "my_apex",
			src: "my_apex.apex",
		}
		prebuilt_kernel_modules {
			name: "my_kernel_modules",
			srcs: ["module.ko"],
		}
		prebuilt_build_tool {
			name: "my_build_tool",
			src: "tool.sh",
		}
		prebuilt_build_tool {
			name: "kernel_modules_builder",
			src: "tool.sh",
		}
		prebuilt_build_tool {
			name: "merge_zips",
			src: "tool.sh",
		}
		prebuilt_build_tool {
			name: "depmod",
			src: "tool.sh",
		}
	`)

	// 1. Verify prebuilt_etc
	etcMod := result.ModuleForTests(t, "foo.conf", "android_arm64_armv8-a").Module()
	etcInfo, ok := android.OtherModuleProvider(result.TestContext, etcMod, android.PrebuiltSourceInfoProvider)
	if !ok {
		t.Errorf("expected PrebuiltSourceInfoProvider to be set on foo.conf")
	} else {
		expected := []string{"foo.conf"}
		var actual []string
		for _, path := range etcInfo.Srcs {
			actual = append(actual, path.String())
		}
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("etc: expected srcs %v, got %v", expected, actual)
		}
	}

	// 2. Verify prebuilt_apex
	apexMod := result.ModuleForTests(t, "my_apex", "android_common_prebuilt_my_apex").Module()
	apexInfo, ok := android.OtherModuleProvider(result.TestContext, apexMod, android.PrebuiltSourceInfoProvider)
	if !ok {
		t.Errorf("expected PrebuiltSourceInfoProvider to be set on my_apex")
	} else {
		expected := []string{"my_apex.apex"}
		var actual []string
		for _, path := range apexInfo.Srcs {
			actual = append(actual, path.String())
		}
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("apex: expected srcs %v, got %v", expected, actual)
		}
	}

	// 3. Verify prebuilt_kernel_modules
	kernelMod := result.ModuleForTests(t, "my_kernel_modules", "android_arm64_armv8-a").Module()
	kernelInfo, ok := android.OtherModuleProvider(result.TestContext, kernelMod, android.PrebuiltSourceInfoProvider)
	if !ok {
		t.Errorf("expected PrebuiltSourceInfoProvider to be set on my_kernel_modules")
	} else {
		expected := []string{"module.ko"}
		var actual []string
		for _, path := range kernelInfo.Srcs {
			actual = append(actual, path.String())
		}
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("kernel: expected srcs %v, got %v", expected, actual)
		}
	}

	// 4. Verify prebuilt_build_tool
	toolMod := result.ModuleForTests(t, "my_build_tool", "linux_glibc_x86_64").Module()
	toolInfo, ok := android.OtherModuleProvider(result.TestContext, toolMod, android.PrebuiltSourceInfoProvider)
	if !ok {
		t.Errorf("expected PrebuiltSourceInfoProvider to be set on my_build_tool")
	} else {
		expected := []string{"tool.sh"}
		var actual []string
		for _, path := range toolInfo.Srcs {
			actual = append(actual, path.String())
		}
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("tool: expected srcs %v, got %v", expected, actual)
		}
	}
}
