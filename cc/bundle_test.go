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

package cc

import (
	"android/soong/android"
	"strings"
	"testing"
)

func assertHasOutput(t *testing.T, ctx android.OtherModuleProviderContext, mod android.ModuleOrProxy, output string) {
	t.Helper()
	found := false
	for _, ps := range android.GetInstallFiles(ctx, mod).PackagingSpecs {
		if ps.RelPathInPackage() == output {
			found = true
		}
	}
	if !found {
		outputs := []string{}
		for _, ps := range android.GetInstallFiles(ctx, mod).PackagingSpecs {
			outputs = append(outputs, ps.RelPathInPackage())
		}
		t.Errorf("output %q not found in %v", output, outputs)
	}
}

func assertHasSymlinkOutput(t *testing.T, ctx android.OtherModuleProviderContext, mod android.ModuleOrProxy, symlink, target string) {
	t.Helper()
	var symlinkOutput android.PackagingSpec
	found := false
	for _, ps := range android.GetInstallFiles(ctx, mod).PackagingSpecs {
		if ps.RelPathInPackage() == symlink {
			symlinkOutput = ps
			found = true
		}
	}
	if found {
		android.AssertStringEquals(t, "symlink expected", target, symlinkOutput.SymlinkTarget())
	} else {
		outputs := []string{}
		for _, ps := range android.GetInstallFiles(ctx, mod).PackagingSpecs {
			outputs = append(outputs, ps.RelPathInPackage())
		}
		t.Errorf("symlink %q not found in %v", symlink, outputs)
	}
}

func TestBundleLibrary(t *testing.T) {
	t.Parallel()
	t.Run("simple", func(t *testing.T) {
		ctx := testCc(t, `
		cc_library {
			name: "libfoo",
			srcs: ["foo.c"],
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library_bundle {
			name: "libbundle",
			bundled_libs: ["libfoo"],
			redirect_to_bundle: true,
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library {
			name: "libbar",
			srcs: ["bar.c"],
			shared_libs: ["libfoo"],
			system_shared_libs: [],
			split_all_variants: true,
		}`)

		libbundle := ctx.ModuleForTests(t, "libbundle", "android_arm64_armv8-a_shared")
		android.AssertStringListContains(t, "libbundle should override libfoo",
			libbundle.Module().Overrides(), "libfoo")
		assertHasOutput(t, ctx, libbundle.Module(), "lib64/libfoo.so")
		assertHasSymlinkOutput(t, ctx, libbundle.Module(), "lib64/libfoo.so", "libbundle.so")
	})

	t.Run("bundleIntoSingle", func(t *testing.T) {
		ctx := testCc(t, `
		cc_library {
			name: "libuser",
			shared_libs: ["libfoo", "libbar"],
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library_bundle {
			name: "libbundle",
			bundled_libs: ["libfoo", "libbar"],
			redirect_to_bundle: true,
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library {
			name: "libfoo",
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library {
			name: "libbar",
			system_shared_libs: [],
			split_all_variants: true,
		}`)

		libbundle := ctx.ModuleForTests(t, "libbundle", "android_arm64_armv8-a_shared")
		android.AssertStringListContains(t, "libbundle should override libfoo",
			libbundle.Module().Overrides(), "libfoo")
		android.AssertStringListContains(t, "libbundle should override libbar",
			libbundle.Module().Overrides(), "libbar")
	})

	t.Run("multipleBundles", func(t *testing.T) {
		ctx := testCc(t, `
		cc_library {
			name: "libuser",
			shared_libs: ["libfoo", "libbar"],
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library_bundle {
			name: "libbundleA",
			bundled_libs: ["libfoo"],
			redirect_to_bundle: true,
			shared_libs: ["libbar"],
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library_bundle {
			name: "libbundleB",
			bundled_libs: ["libbar"],
			redirect_to_bundle: true,
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library {
			name: "libfoo",
			shared_libs: ["libbar"],
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library {
			name: "libbar",
			system_shared_libs: [],
			split_all_variants: true,
		}`)

		libbundleA := ctx.ModuleForTests(t, "libbundleA", "android_arm64_armv8-a_shared")
		android.AssertStringListContains(t, "libbundleA should override libfoo",
			libbundleA.Module().Overrides(), "libfoo")
		libbundleB := ctx.ModuleForTests(t, "libbundleB", "android_arm64_armv8-a_shared")
		android.AssertStringListContains(t, "libbundleB should override libbar",
			libbundleB.Module().Overrides(), "libbar")
	})

	t.Run("dependency among bundled libs", func(t *testing.T) {
		testCc(t, `
		cc_library {
			name: "libfoo",
			srcs: ["foo.c"],
			shared_libs: ["libbar"],
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library {
			name: "libbar",
			srcs: ["bar.c"],
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library_bundle {
			name: "libbundle",
			bundled_libs: ["libfoo", "libbar"],
			redirect_to_bundle: true,
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library {
			name: "libuser",
			srcs: ["user.c"],
			shared_libs: ["libfoo"],
			system_shared_libs: [],
			split_all_variants: true,
		}`)

		// No error expected
	})
}

func TestBundleLibrary_NativeBridgeNotSupported(t *testing.T) {
	t.Parallel()
	android.GroupFixturePreparers(
		prepareForCcTest,
		android.FixtureModifyConfig(func(config android.Config) {
			config.Targets[android.Android] = []android.Target{
				{Os: android.Android, Arch: android.Arch{ArchType: android.X86_64, ArchVariant: "", Abi: []string{"x86_64"}}},
				{Os: android.Android, Arch: android.Arch{ArchType: android.Arm64, ArchVariant: "armv8-a", Abi: []string{"arm64-v8a"}}, NativeBridge: android.NativeBridgeEnabled},
			}
		}),
	).RunTestWithBp(t, `
		cc_library {
			name: "libfoo",
			srcs: ["foo.c"],
			stl: "none",
			system_shared_libs: [],

			native_bridge_supported: true,
		}
		cc_library {
			name: "libuser",
			srcs: ["user.c"],
			stl: "none",
			system_shared_libs: [],
			shared_libs: ["libfoo"],

			native_bridge_supported: true,
			split_all_variants: true,
		}
		cc_library_bundle {
			name: "libbundle",
			bundled_libs: ["libfoo"],
			redirect_to_bundle: true,
		}`)
}

func TestBundleLibrary_NoRedirect(t *testing.T) {
	t.Parallel()
	ctx := testCc(t, `
	cc_library {
		name: "libfoo",
		srcs: ["foo.c"],
		system_shared_libs: [],
		split_all_variants: true,
	}

	cc_library_bundle {
		name: "libbundle",
		bundled_libs: ["libfoo"],
		redirect_to_bundle: false,
		system_shared_libs: [],
		split_all_variants: true,
	}

	cc_library {
		name: "libbar",
		srcs: ["bar.c"],
		shared_libs: ["libfoo"],
		system_shared_libs: [],
		split_all_variants: true,
	}`)

	libbundle := ctx.ModuleForTests(t, "libbundle", "android_arm64_armv8-a_shared")
	assertHasOutput(t, ctx, libbundle.Module(), "lib64/bundles/libfoo.so")
	assertHasSymlinkOutput(t, ctx, libbundle.Module(), "lib64/bundles/libfoo.so", "libbundle.so")
}

func TestBundleLibrary_Stem(t *testing.T) {
	t.Parallel()
	ctx := testCc(t, `
	cc_library {
		name: "libfoo",
		srcs: ["foo.c"],
		stem: "libfoo_alt",
	}

	cc_library_bundle {
		name: "libbundle",
		bundled_libs: ["libfoo"],
		redirect_to_bundle: false,
	}`)

	libbundle := ctx.ModuleForTests(t, "libbundle", "android_arm64_armv8-a_shared")
	assertHasSymlinkOutput(t, ctx, libbundle.Module(), "lib64/bundles/libfoo_alt.so", "libbundle.so")
}

func TestBundleLibrary_RelativeInstallPathError(t *testing.T) {
	t.Parallel()
	prepareForCcTest.
		ExtendWithErrorHandler(android.FixtureExpectsAtLeastOneErrorMatchingPattern(`bundled library "libfoo" cannot have relative_install_path`)).
		RunTestWithBp(t, `
	cc_library {
		name: "libfoo",
		srcs: ["foo.c"],
		relative_install_path: "foo",
		split_all_variants: true,
	}

	cc_library_bundle {
		name: "libbundle",
		bundled_libs: ["libfoo"],
		redirect_to_bundle: false,
	}`)
}

func TestBundleLibrary_SharedLibAutomatic(t *testing.T) {
	t.Parallel()
	ctx := testCc(t, `
	cc_library {
		name: "libfoo",
		srcs: ["foo.c"],
		shared_libs: ["libexternal"],
	}

	cc_library {
		name: "libexternal",
		srcs: ["ext.c"],
	}

	cc_library_bundle {
		name: "libbundle",
		bundled_libs: ["libfoo"],
		redirect_to_bundle: false,
	}`)

	// Verify that libbundle depends on libexternal.so
	libbundle := ctx.ModuleForTests(t, "libbundle", "android_arm64_armv8-a_shared")
	ldRule := libbundle.Rule("ld")
	found := false
	for _, dep := range ldRule.Implicits {
		if strings.HasSuffix(dep.String(), "/libexternal.so") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected libbundle to depend on libexternal. Not found in %v", ldRule.Implicits)
	}
}

func TestBundleLibraryStaticDeduplication(t *testing.T) {
	t.Parallel()
	ctx := testCc(t, `
		cc_library_bundle {
			name: "libbundle",
			bundled_libs: ["libfoo", "libbar"],
			redirect_to_bundle: true,
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library {
			name: "libfoo",
			srcs: ["foo.c"],
			whole_static_libs: ["libbar"],
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library {
			name: "libbar",
			srcs: ["bar.c"],
			system_shared_libs: [],
			split_all_variants: true,
		}
	`)

	libbundle := ctx.ModuleForTests(t, "libbundle", "android_arm64_armv8-a_shared")
	ldRule := libbundle.Rule("ld")

	// Verify that libfoo.a is in the implicits (linked whole)
	hasFooLib := false
	// Verify that libbar.a is NOT in the implicits (deduplicated!)
	hasBarLib := false
	for _, implicit := range ldRule.Implicits {
		if strings.Contains(implicit.String(), "/libfoo.a") {
			hasFooLib = true
		}
		if strings.Contains(implicit.String(), "/libbar.a") {
			hasBarLib = true
		}
	}
	if !hasFooLib {
		t.Errorf("expected libbundle to link against libfoo.a, but not found in implicits: %v", ldRule.Implicits)
	}
	if hasBarLib {
		t.Errorf("expected libbundle NOT to link against libbar.a (should be deduplicated), but found in implicits: %v", ldRule.Implicits)
	}
}

func TestBundleLibraryTransitiveStaticLibs(t *testing.T) {
	t.Parallel()
	ctx := testCc(t, `
		cc_library_bundle {
			name: "libbundle",
			bundled_libs: ["libfoo"],
			redirect_to_bundle: true,
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library {
			name: "libfoo",
			srcs: ["foo.c"],
			static_libs: ["libbar"], // normal static lib!
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library {
			name: "libbar",
			srcs: ["bar.c"],
			system_shared_libs: [],
			split_all_variants: true,
		}
	`)

	libbundle := ctx.ModuleForTests(t, "libbundle", "android_arm64_armv8-a_shared")
	ldRule := libbundle.Rule("ld")

	// Verify that libbar.a is linked!
	hasBarLib := false
	for _, implicit := range ldRule.Implicits {
		if strings.Contains(implicit.String(), "/libbar.a") {
			hasBarLib = true
		}
	}
	if !hasBarLib {
		t.Errorf("expected libbundle to link against libbar.a (transitive static dependency of libfoo), but not found in implicits: %v", ldRule.Implicits)
	}
}

func TestBundleLibrary_AfdoDisabled(t *testing.T) {
	t.Parallel()
	result := android.GroupFixturePreparers(
		PrepareForTestWithFdoProfile,
		prepareForCcTest,
		android.FixtureAddTextFile("fdo_profiles_package/libfoo.afdo", ""),
		android.FixtureModifyProductVariables(func(variables android.FixtureProductVariables) {
			variables.AfdoProfiles = []string{
				"libfoo://fdo_profiles_package:libfoo_afdo",
			}
		}),
		android.FixtureMergeEnv(map[string]string{
			"SOONG_GENERATE_AFDO_PROFILES": "true",
		}),
		android.MockFS{
			"fdo_profiles_package/Android.bp": []byte(`
				fdo_profile {
					name: "libfoo_afdo",
					profile: "libfoo.afdo",
				}
			`),
		}.AddToFixture(),
	).RunTestWithBp(t, `
		cc_library_bundle {
			name: "libbundle",
			bundled_libs: ["libfoo"],
		}

		cc_library {
			name: "libfoo",
			srcs: ["foo.c"],
			afdo: true,
			system_shared_libs: [],
		}
	`)

	// The dependency graph should be:
	//                        libfoo (shared)        -> libfoo (static-afdo)
	//  libbundle (shared) -> libfoo (shared-bundle) -> libfoo (static)

	libbundle := result.ModuleForTests(t, "libbundle", "android_arm64_armv8-a_shared")
	libfooShared := result.ModuleForTests(t, "libfoo", "android_arm64_armv8-a_shared")
	libfooSharedBundle := result.ModuleForTests(t, "libfoo", "android_arm64_armv8-a_shared_bundle")
	libfooStatic := result.ModuleForTests(t, "libfoo", "android_arm64_armv8-a_static")
	libfooStaticAfdo := result.ModuleForTests(t, "libfoo", "android_arm64_armv8-a_static_afdo-libfoo")

	android.AssertHasDirectDep(t, result, libbundle.Module(), libfooSharedBundle.Module())
	android.AssertHasDirectDep(t, result, libfooSharedBundle.Module(), libfooStatic.Module())
	android.AssertHasDirectDep(t, result, libfooShared.Module(), libfooStaticAfdo.Module())

	// libfoo(static) should be AFDO-disabled
	cflagsBundled := libfooStatic.Output("obj/foo.o").Args["cFlags"]
	if strings.Contains(cflagsBundled, "-fprofile-sample-use") {
		t.Errorf("expected AFDO to be disabled for bundled library variant, but cflags contained -fprofile-sample-use: %q", cflagsBundled)
	}
}

func TestBundleLibrary_SharedOnly(t *testing.T) {
	t.Parallel()
	bp := `
		cc_library_bundle {
			name: "libbundle",
			bundled_libs: ["libfoo"],
		}

		cc_library_shared {
			name: "libfoo",
			srcs: ["foo.c"],
			shared: {
				cflags: ["-DSHARED_ONLY"],
			},
			system_shared_libs: [],
		}

		cc_library {
			name: "libconsumer",
			srcs: ["consumer.c"],
			shared_libs: ["libfoo"],
			system_shared_libs: [],
		}
	`

	result := android.GroupFixturePreparers(
		prepareForCcTest,
	).RunTestWithBp(t, bp)

	// Verify that the bundle variant uses the shared properties (cflags)
	libfooForBundle := result.ModuleForTests(t, "libfoo", "android_arm64_armv8-a_shared_bundle")
	cflagsBundled := libfooForBundle.Output("obj/foo.o").Args["cFlags"]
	if !strings.Contains(cflagsBundled, "-DSHARED_ONLY") {
		t.Errorf("expected bundle variant to have -DSHARED_ONLY, but cflags was: %q", cflagsBundled)
	}
}

func TestBundleLibrary_DedupSharedLib(t *testing.T) {
	t.Parallel()
	ctx := testCc(t, `
		cc_library_bundle {
			name: "libbundle",
			bundled_libs: ["libfoo", "libbar"],
		}

		cc_library {
			name: "libfoo",
			srcs: ["foo.c"],
			shared_libs: ["libbar", "libbaz"],
		}

		cc_library {
			name: "libbar",
			srcs: ["bar.c"],
			shared_libs: ["libbaz"],
		}

		cc_library {
			name: "libbaz",
			srcs: ["baz.c"],
		}
	`)

	libbundle := ctx.ModuleForTests(t, "libbundle", "android_arm64_armv8-a_shared")
	ldRule := libbundle.Rule("ld")

	// Verify that libfoo.a is in the implicits (linked whole)
	hasFooLib := false
	// Verify that libbar.a is in the implicits (deduplicated!)
	hasBarLib := false
	for _, implicit := range ldRule.Implicits {
		if strings.Contains(implicit.String(), "/libfoo.a") {
			hasFooLib = true
		}
		if strings.Contains(implicit.String(), "/libbar.a") {
			hasBarLib = true
		}
	}
	if !hasFooLib {
		t.Errorf("expected libbundle to link against libfoo.a, but not found in implicits: %v", ldRule.Implicits)
	}
	if !hasBarLib {
		t.Errorf("expected libbundle to link against libbar.a, but not found in implicits: %v", ldRule.Implicits)
	}

	android.AssertStringDoesNotContain(t, "expected libfoo.so is deduped from libFlags", ldRule.Args["libFlags"], "/libfoo.so")
	android.AssertStringDoesNotContain(t, "expected libbar.so is deduped from libFlags", ldRule.Args["libFlags"], "/libbar.so")
	android.AssertStringDoesContain(t, "expected libbaz.so is lifted", ldRule.Args["libFlags"], "/libbaz.so")
}
