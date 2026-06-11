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

package java

import (
	"android/soong/android"
	"android/soong/genrule"
	"fmt"
	"github.com/google/blueprint/proptools"
	"strings"
)

// javaStatsLogLibrary represents a Soong module that generates a Java API wrapper
// for Android statsd atoms using the stats-log-api-gen tool. It manages both the
// code generation (via a dynamic genrule) and compilation (via a dynamic java_library).
type javaStatsLogLibrary struct {
	android.ModuleBase
	properties JavaStatsLogLibraryProperties
}

// JavaStatsLogLibraryProperties defines the blueprint configuration properties
// for the java_stats_log_library module type.
type JavaStatsLogLibraryProperties struct {
	// The module name passed to stats-log-api-gen --module
	Module_name string

	// The java package for the generated class (passed to --javaPackage)
	Package_name string

	// The name of the generated java class (passed to --javaClass)
	Class_name string

	// Lowest API level to support (passed to --minApiLevel)
	Min_api_level *string

	// Include support for logging WorkSource objects (passed to --worksource)
	Worksource_support *bool

	// Generate java classes with non-static methods (passed to --nonStatic)
	Non_static *bool

	// sdk_version of the generated java_library
	Sdk_version *string

	// min_sdk_version of the generated java_library
	Min_sdk_version *string

	// apex_available targets for the generated java_library
	Apex_available []string
}

// JavaStatsLogLibraryFactory initializes and returns a new javaStatsLogLibrary module instance.
// It sets up the properties struct and registers a load hook to create the child genrule
// and java_library modules dynamically at parser load time.
func JavaStatsLogLibraryFactory() android.Module {
	m := &javaStatsLogLibrary{}
	m.AddProperties(&m.properties)
	android.InitAndroidModule(m)
	// Register the load hook to dynamically generate the build targets.
	android.AddLoadHook(m, func(ctx android.LoadHookContext) { javaStatsLogLibraryHook(ctx, m) })
	return m
}

// Name returns the formatted name of the stats log library module.
func (m *javaStatsLogLibrary) Name() string {
	return m.BaseModuleName() + "_stats_log_library"
}

// BaseModuleName returns the original name specified in the Android.bp file.
func (m *javaStatsLogLibrary) BaseModuleName() string {
	return m.ModuleBase.Name()
}

// GenerateAndroidBuildActions is a no-op since all build actions are handled
// by the dynamically generated child genrule and java_library modules.
func (m *javaStatsLogLibrary) GenerateAndroidBuildActions(ctx android.ModuleContext) {
}

// javaStatsLogLibraryHook is executed during the load phase of the Soong parsing cycle.
// It parses the module configuration properties, constructs the code generator command line,
// instantiates a dynamic genrule module to run stats-log-api-gen, and then instantiates
// a dynamic java_library module to compile the generated Java source file.
func javaStatsLogLibraryHook(ctx android.LoadHookContext, m *javaStatsLogLibrary) {
	baseName := m.BaseModuleName()
	genruleName := baseName + "-gen"
	packageName := m.properties.Package_name
	className := m.properties.Class_name
	moduleName := m.properties.Module_name

	// 1. Validate mandatory configuration properties.
	if moduleName == "" {
		ctx.PropertyErrorf("module_name", "can't be empty")
	}
	if packageName == "" {
		ctx.PropertyErrorf("package_name", "can't be empty")
	}
	if className == "" {
		ctx.PropertyErrorf("class_name", "can't be empty")
	}

	// 2. Construct the stats-log-api-gen command line arguments.
	cmd := fmt.Sprintf("$(location stats-log-api-gen) --java $(out) --module %s --javaPackage %s --javaClass %s",
		moduleName, packageName, className)

	if m.properties.Min_api_level != nil {
		cmd += fmt.Sprintf(" --minApiLevel %s", *m.properties.Min_api_level)
	}
	if m.properties.Non_static != nil && *m.properties.Non_static {
		cmd += " --nonStatic"
	}
	if m.properties.Worksource_support != nil && *m.properties.Worksource_support {
		cmd += " --worksource"
	}

	// 3. Map java package to the output directory path required by Soong output structures.
	outPath := strings.ReplaceAll(packageName, ".", "/") + "/" + className + ".java"

	// Define properties for the dynamic genrule module.
	type genruleProps struct {
		Name  *string
		Tools []string
		Cmd   *string
		Out   []string
	}

	// 4. Register the dynamic genrule module to run the code generator.
	ctx.CreateModule(genrule.GenRuleFactory, &genruleProps{
		Name:  proptools.StringPtr(genruleName),
		Tools: []string{"stats-log-api-gen"},
		Cmd:   proptools.StringPtr(cmd),
		Out:   []string{outPath},
	})

	// Define properties for the dynamic java_library module.
	type javaLibraryProperties struct {
		Name            *string
		Srcs            []string
		Libs            []string
		Sdk_version     *string
		Min_sdk_version *string
		Apex_available  []string
	}

	// Link androidx.annotation annotations as shared header dependencies.
	// This is required because the generated Java code (from stats-log-api-gen)
	// imports and uses 'androidx.annotation.RequiresApi' and 'androidx.annotation.VisibleForTesting'.
	// We use 'Libs' instead of 'Static_libs' to make them compile-time dependencies only
	// and prevent duplicate class conflicts during static linking.
	libs := []string{"androidx.annotation_annotation"}

	// 5. Register the dynamic java_library module referencing the genrule output as its source.
	ctx.CreateModule(LibraryFactory, &javaLibraryProperties{
		Name:            proptools.StringPtr(baseName),
		Srcs:            []string{":" + genruleName},
		Libs:            libs,
		Sdk_version:     m.properties.Sdk_version,
		Min_sdk_version: m.properties.Min_sdk_version,
		Apex_available:  m.properties.Apex_available,
	})
}
