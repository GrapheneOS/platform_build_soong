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
