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
	"strings"
)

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
