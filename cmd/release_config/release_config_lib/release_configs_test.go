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

package release_config_lib

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rc_proto "android/soong/cmd/release_config/release_config_proto"
	"google.golang.org/protobuf/proto"
)

func TestConflictingAliases(t *testing.T) {
	tempDir := t.TempDir()

	// Create first release_config_map.textproto
	map1Path := filepath.Join(tempDir, "map1", "release_config_map.textproto")
	if err := os.MkdirAll(filepath.Dir(map1Path), 0755); err != nil {
		t.Fatal(err)
	}
	map1 := &rc_proto.ReleaseConfigMap{
		Aliases: []*rc_proto.ReleaseAlias{
			{
				Name:   proto.String("alias1"),
				Target: proto.String("target1"),
			},
		},
		DefaultContainers: []string{"system"},
	}
	if err := WriteMessage(map1Path, map1); err != nil {
		t.Fatal(err)
	}

	// Create second release_config_map.textproto with conflicting alias
	map2Path := filepath.Join(tempDir, "map2", "release_config_map.textproto")
	if err := os.MkdirAll(filepath.Dir(map2Path), 0755); err != nil {
		t.Fatal(err)
	}
	map2 := &rc_proto.ReleaseConfigMap{
		Aliases: []*rc_proto.ReleaseAlias{
			{
				Name:   proto.String("alias1"),
				Target: proto.String("target2"),
			},
		},
		DefaultContainers: []string{"system"},
	}
	if err := WriteMessage(map2Path, map2); err != nil {
		t.Fatal(err)
	}

	configs := ReleaseConfigsFactory(false, "variant")
	ctx := createLoadContext(configs, false)

	// Load the first map
	_, err := configs.LoadReleaseConfigMap(ctx, map1Path, 0, false)
	if err != nil {
		t.Fatal(err)
	}

	// Load the second map (should generate error in ctx.errorsChan)
	_, err = configs.LoadReleaseConfigMap(ctx, map2Path, 1, false)
	if err != nil {
		t.Fatal(err)
	}

	// Check for errors
	select {
	case err := <-ctx.errorsChan:
		expectedMsg := fmt.Sprintf("Conflicting alias declarations for alias1:\n  target1 (in %s)\n  target2 (in %s)", map1Path, map2Path)
		if !strings.Contains(err.Error(), "Conflicting alias declarations for alias1") {
			t.Errorf("Expected conflicting alias error, got: %v", err)
		}
		if err.Error() != expectedMsg {
			t.Errorf("Expected error message:\n%s\nGot:\n%s", expectedMsg, err.Error())
		}
	default:
		t.Errorf("Expected an error for conflicting aliases, but none was found")
	}
}

func TestAliasMissingTarget(t *testing.T) {
	tempDir := t.TempDir()

	mapPath := filepath.Join(tempDir, "release_config_map.textproto")
	mapProto := &rc_proto.ReleaseConfigMap{
		Aliases: []*rc_proto.ReleaseAlias{
			{
				Name: proto.String("alias1"),
				// Target is missing
			},
		},
		DefaultContainers: []string{"system"},
	}
	if err := WriteMessage(mapPath, mapProto); err != nil {
		t.Fatal(err)
	}

	configs := ReleaseConfigsFactory(false, "variant")
	ctx := createLoadContext(configs, false)

	_, err := configs.LoadReleaseConfigMap(ctx, mapPath, 0, false)
	if err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-ctx.errorsChan:
		expectedMsg := fmt.Sprintf("Alias alias1 does not specify a target in %s", mapPath)
		if err.Error() != expectedMsg {
			t.Errorf("Expected error message:\n%s\nGot:\n%s", expectedMsg, err.Error())
		}
	default:
		t.Errorf("Expected an error for alias missing target, but none was found")
	}
}
