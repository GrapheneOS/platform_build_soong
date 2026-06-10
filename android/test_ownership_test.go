// Copyright 2026 The Android Open Source Project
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

package android

import (
	"testing"
)

var testOwnershipTests = []struct {
	name           string
	fs             MockFS
	expectedErrors []string
}{
	{
		name: "valid test_ownership",
		fs: map[string][]byte{
			"Android.bp": []byte(`
				test_ownership {
					name: "valid_owner",
					test_module: "MyTestModule",
					component_id: 12345,
					class_owners: [
						{
							class_pattern: "com.example.Test",
							team: "my_team",
						},
						{
							class_pattern: "com.example.Test2",
							component_id: 67890,
						},
					],
				}
				team {
					name: "my_team",
					trendy_team_id: "999",
				}
			`),
		},
	},
}

func TestTestOwnership(t *testing.T) {
	for _, test := range testOwnershipTests {
		t.Run(test.name, func(t *testing.T) {
			GroupFixturePreparers(
				PrepareForTestWithTeamBuildComponents,
				PrepareForTestWithTestOwnership,
				test.fs.AddToFixture(),
			).
				ExtendWithErrorHandler(FixtureExpectsAllErrorsToMatchAPattern(test.expectedErrors)).
				RunTest(t)
		})
	}
}

var PrepareForTestWithTestOwnership = FixtureRegisterWithContext(RegisterTestOwnershipBuildComponents)
