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

package build

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"android/soong/ui/logger"
	"android/soong/ui/status"
)

type mockStatusOutput struct {
	flushed bool
}

func (m *mockStatusOutput) StartAction(action *status.Action, counts status.Counts)       {}
func (m *mockStatusOutput) FinishAction(result status.ActionResult, counts status.Counts) {}
func (m *mockStatusOutput) Message(level status.MsgLevel, msg string)                     {}
func (m *mockStatusOutput) Flush() {
	m.flushed = true
}
func (m *mockStatusOutput) Write(p []byte) (n int, err error) {
	return len(p), nil
}

func TestStartCIPDProxyServer_FailureResetsTerminal(t *testing.T) {
	// Create temp directory for sandbox
	tmpDir, err := os.MkdirTemp("", "cipd_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	// Change working directory to tmpDir
	curDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(curDir)
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}

	// Create dummy build/soong/root.bp to pass checkTopDir
	err = os.MkdirAll("build/soong", 0755)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile("build/soong/root.bp", []byte{}, 0644)
	if err != nil {
		t.Fatal(err)
	}

	// Create a dummy config to get HostPrebuiltTag
	dummyConfig := Config{&configImpl{
		environ: &Environment{},
	}}
	hostTag := dummyConfig.HostPrebuiltTag()

	// Create fake cipd binary directory
	cipdBinDir := filepath.Join("prebuilts/cipd", hostTag)
	err = os.MkdirAll(cipdBinDir, 0755)
	if err != nil {
		t.Fatal(err)
	}

	// Create a fake cipd binary that exits immediately (which causes EOF on stdout)
	fakeCipdPath := filepath.Join(cipdBinDir, "cipd")
	err = os.WriteFile(fakeCipdPath, []byte("#!/bin/bash\nexit 1\n"), 0755)
	if err != nil {
		t.Fatal(err)
	}

	// Setup config
	env := &Environment{}
	env.Set("OUT_DIR", "out")
	config := Config{&configImpl{
		environ: env,
	}}

	// Ensure out directory exists
	err = os.MkdirAll(config.SoongOutDir(), 0755)
	if err != nil {
		t.Fatal(err)
	}

	socketPath := filepath.Join(config.SoongOutDir(), "cipd_proxy.sock")

	// Setup context with mock status
	stat := &status.Status{}
	mockOutput := &mockStatusOutput{}
	stat.AddOutput(mockOutput)

	ctx := Context{&ContextImpl{
		Context: context.Background(),
		Logger:  logger.New(io.Discard),
		Writer:  io.Discard,
		Status:  stat,
	}}

	expectedErr := "reading from cipd process"
	panicOccurred := false

	// Mimic main.go defer structure
	defer func() {
		if !mockOutput.flushed {
			t.Errorf("Expected terminal to be reset (flushed)")
		}
	}()
	defer ctx.Status.Finish()
	defer logger.Recover(func(err error) {
		panicOccurred = true
		got := err.Error()
		if !strings.Contains(got, expectedErr) {
			t.Errorf("got %q, want %q to be contained in error", got, expectedErr)
		}

		// Check if the socket was cleaned up
		if _, err := os.Stat(socketPath); err == nil {
			t.Errorf("Socket file %s was NOT cleaned up after failure", socketPath)
		} else if !os.IsNotExist(err) {
			t.Errorf("Error checking socket file: %v", err)
		}
	})

	startCIPDProxyServer(ctx, config)

	if !panicOccurred {
		t.Errorf("Expected panic but it succeeded")
	}
}
