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
	"path/filepath"
	"strings"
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

func extractChangedFiles(ci *changeInfo) []string {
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
	return changedFiles
}
