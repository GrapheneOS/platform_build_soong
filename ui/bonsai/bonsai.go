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
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/google/blueprint/pathtools"
)

type changeInfo struct {
	Changes []struct {
		ProjectPath string `json:"projectPath"`
		Project     string `json:"project"`
		Revisions   []struct {
			FileInfos []struct {
				Path string `json:"path"`
			} `json:"fileInfos"`
		} `json:"revisions"`
	} `json:"changes"`
}

type extraOption struct {
	Key    string   `json:"key"`
	Values []string `json:"values"`
}

type testInfo struct {
	TargetTestModules []string      `json:"targetTestModules"`
	ExtraOptions      []extraOption `json:"extraOptions"`
}

type testContext struct {
	TestInfos []testInfo `json:"testInfos"`
}

type buildContext struct {
	TestContext testContext `json:"testContext"`
}

// parseBuildContextFilters extracts test-mapping-test-group targets, include-filter overrides, and records exclude-filter items.
func parseBuildContextFilters(ctx Context, buildContextPath string, targetGroups, extractedTests map[string]bool) (inc, exc []string) {
	data, err := os.ReadFile(buildContextPath)
	if err != nil {
		return nil, nil
	}
	var bc buildContext
	if err := json.Unmarshal(data, &bc); err != nil {
		if ctx != nil {
			ctx.Fatalf("[Bonsai] Failed to parse BUILD_CONTEXT JSON file at %s: %v", buildContextPath, err)
		}
		return nil, nil
	}
	for _, ti := range bc.TestContext.TestInfos {
		for _, mod := range ti.TargetTestModules {
			if mod != "" {
				extractedTests[mod] = true
				inc = append(inc, mod)
			}
		}
		for _, opt := range ti.ExtraOptions {
			for _, val := range opt.Values {
				val = strings.TrimSpace(val)
				if val == "" {
					continue
				}
				if opt.Key == "test-mapping-test-group" {
					targetGroups[val] = true
				} else if opt.Key == "include-filter" {
					if baseMod := extractBaseModuleName(val); baseMod != "" {
						extractedTests[baseMod] = true
						inc = append(inc, baseMod)
					}
				} else if opt.Key == "exclude-filter" {
					exc = append(exc, val)
				}
			}
		}
	}
	return inc, exc
}

func resolveFile(envVal string, fallbacks ...string) string {
	if envVal != "" {
		if _, err := os.Stat(envVal); err == nil {
			return envVal
		}
	}
	for _, fb := range fallbacks {
		if fb != "" {
			if _, err := os.Stat(fb); err == nil {
				return fb
			}
		}
	}
	return ""
}

func writeDisabledFilterFile(config Config) {
	filterFile := filepath.Join(config.OutDir(), "bonsai_filter.txt")
	pathtools.WriteFileIfChanged(filterFile, []byte("# BONSAI_DISABLED\n"), 0644)
}

func writeDisabledSummary(config Config, reason string) {
	if config.Dist() {
		bonsaiLogDir := filepath.Join(config.LogsDir(), "bonsai")
		os.MkdirAll(bonsaiLogDir, 0755)
		summary := BonsaiDebugSummary{
			Active:         false,
			DisabledReason: reason,
		}
		if sumData, _ := json.MarshalIndent(summary, "", "  "); len(sumData) > 0 {
			pathtools.WriteFileIfChanged(filepath.Join(bonsaiLogDir, "bonsai_debug_summary.json"), sumData, 0644)
		}
	}
}

// BonsaiShouldRun returns true if the CHANGE_INFO environment variable is set.
func BonsaiShouldRun(config Config) bool {
	return os.Getenv("CHANGE_INFO") != ""
}

// RunGenerator is an alias for RunBonsaiGenerator for idiomatic usage.
func RunGenerator(ctx Context, config Config) {
	RunBonsaiGenerator(ctx, config)
}

// RunBonsaiGenerator parses Gerrit CHANGE_INFO and produces out/bonsai_filter.txt
func RunBonsaiGenerator(ctx Context, config Config) {
	if !BonsaiShouldRun(config) {
		writeDisabledFilterFile(config)
		return
	}
	filterFile := filepath.Join(config.OutDir(), "bonsai_filter.txt")

	ciPath := resolveFile(os.Getenv("CHANGE_INFO"))

	summary := BonsaiDebugSummary{Active: false}

	data, err := os.ReadFile(ciPath)
	if err != nil {
		writeDisabledFilterFile(config)
		writeDisabledSummary(config, "Could not read CHANGE_INFO file (tried env CHANGE_INFO and default fallbacks)")
		ctx.Verbosef("[Bonsai] Disabled: Could not read CHANGE_INFO at %s", ciPath)
		return
	}
	var ci changeInfo
	if err := json.Unmarshal(data, &ci); err != nil {
		writeDisabledFilterFile(config)
		writeDisabledSummary(config, "Could not parse CHANGE_INFO JSON file at "+ciPath)
		ctx.Fatalf("[Bonsai] Failed to parse CHANGE_INFO JSON file at %s: %v", ciPath, err)
		return
	}

	var changedFiles []string
	for _, ch := range ci.Changes {
		proj := ch.ProjectPath
		if proj == "" {
			proj = strings.TrimPrefix(ch.Project, "platform/")
		}
		for _, rev := range ch.Revisions {
			for _, fi := range rev.FileInfos {
				if fi.Path != "" {
					changedFiles = append(changedFiles, filepath.Join(proj, fi.Path))
				}
			}
		}
	}
	if len(changedFiles) == 0 {
		writeDisabledFilterFile(config)
		writeDisabledSummary(config, "CHANGE_INFO contained 0 changed files")
		return
	}
	summary.ChangedFiles = changedFiles

	knownTMs := loadKnownTestMappings(config)
	tmSet := make(map[string]bool)
	for _, cf := range changedFiles {
		for _, tm := range getTestMappingPaths(cf, knownTMs) {
			tmSet[tm] = true
		}
	}
	for tm := range tmSet {
		summary.TestMappingsFound = append(summary.TestMappingsFound, tm)
	}
	sort.Strings(summary.TestMappingsFound)

	targetGroups := make(map[string]bool)
	extractedTests, visited := make(map[string]bool), make(map[string]bool)

	var bcData []byte
	bcPath := resolveFile(os.Getenv("BUILD_CONTEXT"))
	if bcPath != "" {
		bcData, _ = os.ReadFile(bcPath)
		summary.IncludedFilters, summary.ExcludedFilters = parseBuildContextFilters(ctx, bcPath, targetGroups, extractedTests)
	}
	if len(targetGroups) == 0 {
		targetGroups["presubmit"] = true
	}

	for g := range targetGroups {
		summary.TestMappingGroups = append(summary.TestMappingGroups, g)
	}
	sort.Strings(summary.TestMappingGroups)

	for _, tm := range summary.TestMappingsFound {
		parseTestMappingFile(ctx, tm, targetGroups, extractedTests, visited)
	}

	for t := range extractedTests {
		summary.AllowlistedTests = append(summary.AllowlistedTests, t)
	}
	sort.Strings(summary.AllowlistedTests)
	summary.Active = true

	content := strings.Join(summary.AllowlistedTests, "\n")
	if len(summary.AllowlistedTests) > 0 {
		content += "\n"
	}
	pathtools.WriteFileIfChanged(filterFile, []byte(content), 0644)

	if config.Dist() {
		bonsaiLogDir := filepath.Join(config.LogsDir(), "bonsai")
		os.MkdirAll(bonsaiLogDir, 0755)
		if sumData, _ := json.MarshalIndent(summary, "", "  "); len(sumData) > 0 {
			pathtools.WriteFileIfChanged(filepath.Join(bonsaiLogDir, "bonsai_debug_summary.json"), sumData, 0644)
		}
		pathtools.WriteFileIfChanged(filepath.Join(bonsaiLogDir, "bonsai_filter.txt"), []byte(content), 0644)
		pathtools.WriteFileIfChanged(filepath.Join(bonsaiLogDir, "bonsai_input_change_info.json"), data, 0644)
		if len(bcData) > 0 {
			pathtools.WriteFileIfChanged(filepath.Join(bonsaiLogDir, "bonsai_input_build_context.json"), bcData, 0644)
		}
	}
	ctx.Verbosef("[Bonsai] Found %d TEST_MAPPINGs, allowlisted %d tests.", len(summary.TestMappingsFound), len(summary.AllowlistedTests))
}
