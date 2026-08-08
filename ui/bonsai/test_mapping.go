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
	"regexp"
	"strings"
)

type testMappingItem struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type testMapping map[string][]testMappingItem

var reMulti = regexp.MustCompile(`(?s)/\*.*?\*/`)
var reSingle = regexp.MustCompile(`(?m)//.*$`)

func stripComments(input []byte) []byte {
	return reSingle.ReplaceAll(reMulti.ReplaceAll(input, nil), nil)
}

// extractBaseModuleName extracts the base Soong module name from Tradefed filter strings
// like "arm64-v8a CtsFooTestCases com.google.android.foo.BarTest#testMethod".
func extractBaseModuleName(filter string) string {
	parts := strings.Fields(strings.TrimSpace(filter))
	if len(parts) == 0 {
		return ""
	}
	idx := 0
	if len(parts) > 1 && (strings.Contains(parts[0], "-") || strings.HasPrefix(parts[0], "arm") ||
		strings.HasPrefix(parts[0], "x86") || strings.HasPrefix(parts[0], "mips")) {
		idx = 1
	}
	mod := parts[idx]
	if i := strings.IndexByte(mod, '['); i >= 0 {
		mod = mod[:i]
	}
	return strings.TrimSpace(mod)
}

func parseTestMappingFile(ctx Context, filePath string, targetGroups, extractedTests, visitedMappings map[string]bool) {
	if visitedMappings[filePath] {
		return
	}
	visitedMappings[filePath] = true
	data, err := os.ReadFile(filePath)
	if err != nil {
		return
	}
	var tm testMapping
	if err := json.Unmarshal(stripComments(data), &tm); err != nil {
		if ctx != nil {
			ctx.Fatalf("[Bonsai] Failed to parse TEST_MAPPING JSON file at %s: %v", filePath, err)
		}
		return
	}
	for key, items := range tm {
		if key == "imports" {
			for _, imp := range items {
				if imp.Path != "" {
					parseTestMappingFile(ctx, filepath.Join(imp.Path, "TEST_MAPPING"), targetGroups, extractedTests, visitedMappings)
				}
			}
		} else if targetGroups[key] {
			for _, t := range items {
				if name := extractBaseModuleName(t.Name); name != "" {
					extractedTests[name] = true
				}
			}
		}
	}
}

// loadKnownTestMappings loads TEST_MAPPING paths discovered by Soong's finder.go
// from config.TestMappingFiles() to avoid re-reading files from disk.
func loadKnownTestMappings(config Config) map[string]bool {
	known := make(map[string]bool)
	for _, path := range config.TestMappingFiles() {
		known[path] = true
	}
	return known
}

// getTestMappingPaths discovers applicable TEST_MAPPING files by walking up parent directories
// and matching against the authoritative TEST_MAPPING file set from Soong's finder.go.
func getTestMappingPaths(changedFile string, knownMappings map[string]bool) []string {
	var paths []string
	for dir := filepath.Dir(changedFile); dir != "/" && dir != ""; dir = filepath.Dir(dir) {
		tmPath := filepath.Join(dir, "TEST_MAPPING")
		if knownMappings[tmPath] {
			paths = append(paths, tmPath)
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	return paths
}
