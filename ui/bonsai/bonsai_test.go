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
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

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

func TestBonsaiShouldRun(t *testing.T) {
	t.Setenv("CHANGE_INFO", "/tmp/change_info.json")
	config := &mockConfig{}
	if !BonsaiShouldRun(config) {
		t.Errorf("Expected BonsaiShouldRun to be true when CHANGE_INFO is set")
	}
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
