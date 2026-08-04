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

package bonsai

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestStripComments(t *testing.T) {
	input := []byte(`{
		// single line comment
		"presubmit": [
			/* multi line
			   comment */
			{"name": "foo_test"} // end line comment
		]
	}`)

	expected := `{"presubmit":[{"name":"foo_test"}]}`
	clean := stripComments(input)

	var m map[string]interface{}
	if err := json.Unmarshal(clean, &m); err != nil {
		t.Fatalf("Failed to unmarshal stripped json: %v, raw: %s", err, string(clean))
	}
	if len(m["presubmit"].([]interface{})) != 1 {
		t.Errorf("Expected 1 presubmit entry, got %d, expected json: %s", len(m["presubmit"].([]interface{})), expected)
	}
}

func TestExtractBaseModuleName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"CtsFooTestCases", "CtsFooTestCases"},
		{"arm64-v8a CtsFooTestCases", "CtsFooTestCases"},
		{"CtsFooTestCases com.google.android.foo.BarTest#testMethod", "CtsFooTestCases"},
		{"arm64-v8a CtsFooTestCases com.google.android.foo.BarTest#testMethod", "CtsFooTestCases"},
		{"CtsMainlineTestCases[com.google.android.foo.apex]", "CtsMainlineTestCases"},
	}

	for _, tc := range tests {
		actual := extractBaseModuleName(tc.input)
		if actual != tc.expected {
			t.Errorf("extractBaseModuleName(%q) = %q, expected %q", tc.input, actual, tc.expected)
		}
	}
}

func TestParseTestMappingFile(t *testing.T) {
	tmpDir := t.TempDir()

	subDir := filepath.Join(tmpDir, "sub")
	os.MkdirAll(subDir, 0755)

	subTM := filepath.Join(subDir, "TEST_MAPPING")
	os.WriteFile(subTM, []byte(`{
		"presubmit": [
			{"name": "sub_test"}
		]
	}`), 0644)

	mainTM := filepath.Join(tmpDir, "TEST_MAPPING")
	os.WriteFile(mainTM, []byte(`{
		// comment here
		"presubmit": [
			{"name": "main_test"},
			{"name": "apex_test[com.google.android.sdkext.apex]"}
		],
		"mainline-presubmit": [
			{"name": "mainline_test"}
		],
		"presubmit-large": [
			{"name": "large_test"}
		],
		"postsubmit": [
			{"name": "ignored_postsubmit_test"}
		],
		"imports": [
			{"path": "`+subDir+`"}
		]
	}`), 0644)

	ctx := &mockContext{}
	targetGroups := map[string]bool{"presubmit": true, "mainline-presubmit": true, "presubmit-large": true}
	extractedTests := make(map[string]bool)
	visitedMappings := make(map[string]bool)

	parseTestMappingFile(ctx, mainTM, targetGroups, extractedTests, visitedMappings)

	expected := []string{"apex_test", "large_test", "main_test", "mainline_test", "sub_test"}
	var actual []string
	for testName := range extractedTests {
		actual = append(actual, testName)
	}
	sort.Strings(actual)

	if !reflect.DeepEqual(actual, expected) {
		t.Errorf("Expected extracted tests %v, got %v", expected, actual)
	}

	badTM := filepath.Join(tmpDir, "bad_TEST_MAPPING")
	os.WriteFile(badTM, []byte(`{invalid json`), 0644)
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Errorf("Expected parseTestMappingFile to panic via Fatalf on invalid JSON")
			}
		}()
		parseTestMappingFile(ctx, badTM, targetGroups, make(map[string]bool), make(map[string]bool))
	}()
	if len(ctx.logged) == 0 || !strings.Contains(ctx.logged[len(ctx.logged)-1], "Failed to parse TEST_MAPPING") {
		t.Errorf("Expected parseTestMappingFile to log JSON error, got: %v", ctx.logged)
	}
}

func TestGetTestMappingPaths(t *testing.T) {
	rootTM := "TEST_MAPPING"
	pkgTM := filepath.Join("pkg", "TEST_MAPPING")

	changedFile := filepath.Join("pkg", "sub", "file.go")
	known := map[string]bool{pkgTM: true, rootTM: true}

	paths := getTestMappingPaths(changedFile, known)
	sort.Strings(paths)

	expected := []string{pkgTM, rootTM}
	sort.Strings(expected)

	if !reflect.DeepEqual(paths, expected) {
		t.Errorf("Expected paths %v, got %v", expected, paths)
	}
}

func TestParseBuildContextFilters(t *testing.T) {
	tmpDir := t.TempDir()
	bcPath := filepath.Join(tmpDir, "build_context.json")

	bcJSON := []byte(`{
		"testContext": {
			"testInfos": [
				{
					"name": "cts",
					"isTestMapping": false,
					"targetTestModules": ["TargetModA", "TargetModB"],
					"extraOptions": [
						{"key": "test-mapping-test-group", "values": ["presubmit", "sysui-unit-test"]},
						{"key": "include-filter", "values": ["arm64-v8a IncludedModC com.foo.Bar#test"]},
						{"key": "exclude-filter", "values": ["TargetModB"]}
					]
				}
			]
		}
	}`)
	os.WriteFile(bcPath, bcJSON, 0644)

	ctx := &mockContext{}
	targetGroups := make(map[string]bool)
	extractedTests := make(map[string]bool)
	inc, exc := parseBuildContextFilters(ctx, bcPath, targetGroups, extractedTests)

	sort.Strings(inc)
	sort.Strings(exc)

	expectedInc := []string{"IncludedModC", "TargetModA", "TargetModB"}
	expectedExc := []string{"TargetModB"}

	if !reflect.DeepEqual(inc, expectedInc) {
		t.Errorf("Expected included %v, got %v", expectedInc, inc)
	}
	if !reflect.DeepEqual(exc, expectedExc) {
		t.Errorf("Expected excluded %v, got %v", expectedExc, exc)
	}
	if !targetGroups["sysui-unit-test"] {
		t.Errorf("Expected sysui-unit-test to be in targetGroups after parseBuildContextFilters")
	}
	// Exclude-filter must not delete modules from extractedTests.
	if !extractedTests["TargetModB"] {
		t.Errorf("Expected TargetModB to remain in extractedTests despite exclude-filter")
	}
	if !extractedTests["TargetModA"] || !extractedTests["IncludedModC"] {
		t.Errorf("Expected TargetModA and IncludedModC to be in extractedTests")
	}

	badBcPath := filepath.Join(tmpDir, "bad_build_context.json")
	os.WriteFile(badBcPath, []byte(`{invalid json`), 0644)
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Errorf("Expected parseBuildContextFilters to panic via Fatalf on invalid JSON")
			}
		}()
		parseBuildContextFilters(ctx, badBcPath, targetGroups, make(map[string]bool))
	}()
	if len(ctx.logged) == 0 || !strings.Contains(ctx.logged[len(ctx.logged)-1], "Failed to parse BUILD_CONTEXT") {
		t.Errorf("Expected parseBuildContextFilters to log JSON error, got: %v", ctx.logged)
	}
}

type mockConfig struct {
	outDir           string
	testMappingFiles []string
}

func (m *mockConfig) DistDir() string            { return "" }
func (m *mockConfig) OutDir() string             { return m.outDir }
func (m *mockConfig) Dist() bool                 { return false }
func (m *mockConfig) LogsDir() string            { return "" }
func (m *mockConfig) TestMappingFiles() []string { return m.testMappingFiles }

func TestLoadKnownTestMappings(t *testing.T) {
	config := &mockConfig{
		testMappingFiles: []string{"a/b/TEST_MAPPING", "c/TEST_MAPPING"},
	}
	known := loadKnownTestMappings(config)
	if len(known) != 2 || !known["a/b/TEST_MAPPING"] || !known["c/TEST_MAPPING"] {
		t.Errorf("Expected known test mappings map from config, got %v", known)
	}
}

func TestBonsaiShouldRun(t *testing.T) {
	t.Setenv("CHANGE_INFO", "/tmp/change_info.json")
	config := &mockConfig{}
	if !BonsaiShouldRun(config) {
		t.Errorf("Expected BonsaiShouldRun to be true when CHANGE_INFO is set")
	}
}

type mockContext struct {
	logged []string
}

func (m *mockContext) Verbosef(format string, args ...interface{}) {
	m.logged = append(m.logged, fmt.Sprintf(format, args...))
}

func (m *mockContext) Fatalf(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	m.logged = append(m.logged, msg)
	panic(msg)
}

func TestRunBonsaiGeneratorInactive(t *testing.T) {
	t.Setenv("CHANGE_INFO", "")
	tmpDir := t.TempDir()
	config := &mockConfig{
		outDir: tmpDir,
	}
	ctx := &mockContext{}

	RunBonsaiGenerator(ctx, config)

	if len(ctx.logged) != 0 {
		t.Errorf("Expected 0 log messages when CHANGE_INFO is unset, got %v", ctx.logged)
	}

	filterPath := filepath.Join(tmpDir, "bonsai_filter.txt")
	data, err := os.ReadFile(filterPath)
	if err != nil {
		t.Fatalf("Expected bonsai_filter.txt sentinel file to be created, got error: %v", err)
	}
	if string(data) != "# BONSAI_DISABLED\n" {
		t.Errorf("Expected sentinel # BONSAI_DISABLED\\n, got %q", string(data))
	}
}

func TestRunBonsaiGeneratorInvalidChangeInfo(t *testing.T) {
	tmpDir := t.TempDir()
	badCI := filepath.Join(tmpDir, "change_info.json")
	os.WriteFile(badCI, []byte(`{invalid json`), 0644)
	t.Setenv("CHANGE_INFO", badCI)

	config := &mockConfig{
		outDir: tmpDir,
	}
	ctx := &mockContext{}

	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Errorf("Expected RunBonsaiGenerator to panic via Fatalf on invalid CHANGE_INFO JSON")
			}
		}()
		RunBonsaiGenerator(ctx, config)
	}()
	if len(ctx.logged) == 0 || !strings.Contains(ctx.logged[len(ctx.logged)-1], "Failed to parse CHANGE_INFO") {
		t.Errorf("Expected RunBonsaiGenerator to log JSON error via Fatalf, got: %v", ctx.logged)
	}
}

func TestTestMappingGroupFiltering(t *testing.T) {
	tmpDir := t.TempDir()
	tmPath := filepath.Join(tmpDir, "TEST_MAPPING")
	os.WriteFile(tmPath, []byte(`{
		"presubmit": [
			{"name": "ModCommon"},
			{"name": "ModPresubmitOnly"}
		],
		"sysui-unit-test": [
			{"name": "ModCommon"},
			{"name": "ModSysuiOnly"}
		],
		"postsubmit": [
			{"name": "ModPostsubmit"}
		]
	}`), 0644)

	ctx := &mockContext{}
	targetGroups := map[string]bool{"presubmit": true, "sysui-unit-test": true}
	extractedTests := make(map[string]bool)
	visited := make(map[string]bool)

	parseTestMappingFile(ctx, tmPath, targetGroups, extractedTests, visited)

	expected := []string{"ModCommon", "ModPresubmitOnly", "ModSysuiOnly"}
	var actual []string
	for k := range extractedTests {
		actual = append(actual, k)
	}
	sort.Strings(actual)

	if !reflect.DeepEqual(actual, expected) {
		t.Errorf("Expected extracted %v, got %v", expected, actual)
	}
	if extractedTests["ModPostsubmit"] {
		t.Errorf("Expected ModPostsubmit to be excluded because postsubmit was not in targetGroups")
	}
}
