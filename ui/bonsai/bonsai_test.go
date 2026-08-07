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
	"testing"
)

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
