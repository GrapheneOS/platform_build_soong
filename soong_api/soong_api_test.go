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
