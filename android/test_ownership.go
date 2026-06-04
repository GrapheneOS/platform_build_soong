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
	"github.com/google/blueprint"
)

//go:generate go run ../../blueprint/gobtools/codegen

func init() {
	RegisterTestOwnershipBuildComponents(InitRegistrationContext)
}

func RegisterTestOwnershipBuildComponents(ctx RegistrationContext) {
	ctx.RegisterModuleType("test_ownership", TestOwnershipFactory)
}

// @auto-generate: gob
type classOwnersProperties struct {
	Class_pattern *string
	Team          *string
	Component_id  *int64
}

// @auto-generate: gob
type testOwnershipProperties struct {
	Test_module  *string
	Component_id *int64
	Team         *string
	Class_owners []classOwnersProperties
}

// @auto-generate: gob
type TestOwnershipInfo struct {
	Properties testOwnershipProperties
}

var TestOwnershipInfoProvider = blueprint.NewProvider[TestOwnershipInfo]()

type testOwnershipModule struct {
	ModuleBase
	properties testOwnershipProperties
}

func (t *testOwnershipModule) GenerateAndroidBuildActions(ctx ModuleContext) {
	// TODO(b/521206316): Add full properties validation, specifically ensuring that:
	// 1. Each entry in class_owners provides at least one of 'team' or 'component_id'.
	// 2. Duplicate binding checks are enforced for 'test_module'.
	SetProvider(ctx, TestOwnershipInfoProvider, TestOwnershipInfo{
		Properties: t.properties,
	})
}

func (t *testOwnershipModule) DepsMutator(ctx BottomUpMutatorContext) {
	if t.properties.Team != nil {
		ctx.AddDependency(ctx.Module(), nil, *t.properties.Team)
	}
	for _, classOwner := range t.properties.Class_owners {
		if classOwner.Team != nil {
			ctx.AddDependency(ctx.Module(), nil, *classOwner.Team)
		}
	}
}

func TestOwnershipFactory() Module {
	module := &testOwnershipModule{}
	module.AddProperties(&module.properties)
	InitAndroidModule(module)
	return module
}
