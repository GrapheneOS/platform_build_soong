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
	"strings"
	"testing"
)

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
