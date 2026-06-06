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

	"github.com/google/blueprint"
)

func TestBundleLibrary(t *testing.T) {
	t.Parallel()
	t.Run("simple", func(t *testing.T) {
		ctx := testCc(t, `
		cc_library {
			name: "libfoo",
			srcs: ["foo.c"],
			system_shared_libs: [],
			split_all_variants: true,
			target_bundle: "libbundle",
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

		libfoo := ctx.ModuleForTests(t, "libfoo", "android_arm64_armv8-a_shared").Module().(*Module)
		if !libfoo.Properties.PreventInstall {
			t.Errorf("expected PreventInstall to be true for libfoo")
		}

		// Verify bundle library installation path and symlink
		libbundle := ctx.ModuleForTests(t, "libbundle", "android_arm64_armv8-a_shared")
		libbundleMod := libbundle.Module().(*Module)
		if libbundleMod.RelativeInstallPath() != "" {
			t.Errorf("expected empty relative install path for libbundle, but got %q", libbundleMod.RelativeInstallPath())
		}

		// Verify the symlink rule for libfoo.so
		symlinkOutput := ""
		for _, p := range libbundle.AllOutputs() {
			if strings.HasSuffix(p, "/libfoo.so") && !strings.Contains(p, "/bundles/") {
				symlinkOutput = p
				break
			}
		}

		if symlinkOutput == "" {
			t.Errorf("expected output libfoo.so in system/lib, but not found in %v", libbundle.AllOutputs())
		} else {
			symlinkRule := libbundle.Output(symlinkOutput)
			if symlinkRule.Args["fromPath"] != "libbundle.so" {
				t.Errorf("expected symlink target to be libbundle.so, but got %q", symlinkRule.Args["fromPath"])
			}
		}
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
			target_bundle: "libbundle",
		}

		cc_library {
			name: "libbar",
			system_shared_libs: [],
			split_all_variants: true,
			target_bundle: "libbundle",
		}`)

		libfoo := ctx.ModuleForTests(t, "libfoo", "android_arm64_armv8-a_shared").Module().(*Module)
		if !libfoo.Properties.PreventInstall {
			t.Errorf("expected PreventInstall to be true for libfoo")
		}
		libbar := ctx.ModuleForTests(t, "libbar", "android_arm64_armv8-a_shared").Module().(*Module)
		if !libbar.Properties.PreventInstall {
			t.Errorf("expected PreventInstall to be true for libbar")
		}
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
			target_bundle: "libbundleA",
		}

		cc_library {
			name: "libbar",
			system_shared_libs: [],
			split_all_variants: true,
			target_bundle: "libbundleB",
		}`)

		libfoo := ctx.ModuleForTests(t, "libfoo", "android_arm64_armv8-a_shared").Module().(*Module)
		if !libfoo.Properties.PreventInstall {
			t.Errorf("expected PreventInstall to be true for libfoo")
		}
		libbar := ctx.ModuleForTests(t, "libbar", "android_arm64_armv8-a_shared").Module().(*Module)
		if !libbar.Properties.PreventInstall {
			t.Errorf("expected PreventInstall to be true for libbar")
		}
	})

	t.Run("no redirection for vendor", func(t *testing.T) {
		ctx := testCc(t, `
		cc_library {
			name: "libfoo",
			srcs: ["foo.c"],
			system_shared_libs: [],
			vendor_available: true,
			split_all_variants: true,
			target_bundle: "libbundle",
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
			vendor_available: true,
			split_all_variants: true,
		}`)

		libfooVendor := ctx.ModuleForTests(t, "libfoo", "android_vendor_arm64_armv8-a_shared").Module().(*Module)
		if libfooVendor.Properties.PreventInstall {
			t.Errorf("expected PreventInstall to be false for libfoo vendor variant")
		}
	})

	t.Run("duplicate bundle error", func(t *testing.T) {
		prepareForCcTest.
			ExtendWithErrorHandler(android.FixtureExpectsAtLeastOneErrorMatchingPattern(`bundled in a different module`)).
			RunTestWithBp(t, `
		cc_library {
			name: "libfoo",
			srcs: ["foo.c"],
			system_shared_libs: [],
			split_all_variants: true,
			target_bundle: "libbundle1",
		}

		cc_library_bundle {
			name: "libbundle1",
			bundled_libs: ["libfoo"],
			redirect_to_bundle: true,
			system_shared_libs: [],
		}

		cc_library_bundle {
			name: "libbundle2",
			bundled_libs: ["libfoo"],
			redirect_to_bundle: true,
			system_shared_libs: [],
		}`)
	})

	t.Run("target_bundle missing error", func(t *testing.T) {
		prepareForCcTest.
			ExtendWithErrorHandler(android.FixtureExpectsAtLeastOneErrorMatchingPattern("`target_bundle: \"libbundle\"` is missing")).
			RunTestWithBp(t, `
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
		}`)
	})

	t.Run("target_bundle can be missing if redirect_to_bundle is false", func(t *testing.T) {
		ctx := testCc(t, `
		cc_library {
			name: "libfoo",
			srcs: ["foo.c"],
		}

		cc_library_bundle {
			name: "libbundle",
			bundled_libs: ["libfoo"],
			redirect_to_bundle: false,
		}`)

		fooSymlink := ctx.ModuleForTests(t, "libbundle", "android_arm64_armv8-a_shared").Output("libfoo.so")
		if fooSymlink.Args["fromPath"] != "libbundle.so" {
			t.Errorf("expected symlink target to be libbundle.so, but got %q", fooSymlink.Args["fromPath"])
		}
		if !strings.HasSuffix(fooSymlink.Output.String(), "/bundles/libfoo.so") {
			t.Errorf("expected symlink output to be /bundles/libfoo.so, but got %q", fooSymlink.Output.String())
		}
	})

	t.Run("dependency among bundled libs", func(t *testing.T) {
		testCc(t, `
		cc_library {
			name: "libfoo",
			srcs: ["foo.c"],
			shared_libs: ["libbar"],
			system_shared_libs: [],
			split_all_variants: true,
			target_bundle: "libbundle",
		}

		cc_library {
			name: "libbar",
			srcs: ["bar.c"],
			system_shared_libs: [],
			split_all_variants: true,
			target_bundle: "libbundle",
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

	t.Run("unpicked library with target_bundle", func(t *testing.T) {
		// Test that a library setting target_bundle but not picked by the bundle's bundled_libs
		// does not cause an error. This happens with multi-version AIDL libs.
		testCc(t, `
		cc_library {
			name: "libfoo",
			srcs: ["foo.c"],
			system_shared_libs: [],
			split_all_variants: true,
			target_bundle: "libbundle",
		}

		cc_library {
			name: "libbar",
			srcs: ["bar.c"],
			system_shared_libs: [],
			split_all_variants: true,
			target_bundle: "libbundle",
		}

		cc_library_bundle {
			name: "libbundle",
			bundled_libs: ["libfoo"], // libbar is not picked
			redirect_to_bundle: true,
			system_shared_libs: [],
			split_all_variants: true,
		}

		cc_library {
			name: "libuser",
			srcs: ["user.c"],
			shared_libs: ["libfoo", "libbar"],
			system_shared_libs: [],
			split_all_variants: true,
		}`)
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
			target_bundle: "libbundle",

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
		target_bundle: "libbundle",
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

	// Verify original library is still installed: PreventInstall should be false
	libfoo := ctx.ModuleForTests(t, "libfoo", "android_arm64_armv8-a_shared").Module().(*Module)
	if libfoo.Properties.PreventInstall {
		t.Errorf("expected PreventInstall to be false for libfoo")
	}

	// Verify bundle library installation path and symlink
	libbundle := ctx.ModuleForTests(t, "libbundle", "android_arm64_armv8-a_shared")
	libbundleMod := libbundle.Module().(*Module)
	expectedRelativeInstallPath := "bundles"
	if libbundleMod.RelativeInstallPath() != expectedRelativeInstallPath {
		t.Errorf("expected relative install path %q, but got %q", expectedRelativeInstallPath, libbundleMod.RelativeInstallPath())
	}

	// Verify the symlink rule for libfoo.so
	// The output path will be in the format: out/soong/target/product/test_device/system/lib64/bundles/libfoo.so
	// Since we don't know the exact arch/partition dir structure in the mock, we search by suffix.
	symlinkOutput := ""
	for _, p := range libbundle.AllOutputs() {
		if strings.HasSuffix(p, "bundles/libfoo.so") {
			symlinkOutput = p
			break
		}
	}

	if symlinkOutput == "" {
		t.Errorf("expected output bundles/libfoo.so, but not found in %v", libbundle.AllOutputs())
	} else {
		symlinkRule := libbundle.Output(symlinkOutput)
		if symlinkRule.Args["fromPath"] != "libbundle.so" {
			t.Errorf("expected symlink target to be libbundle.so, but got %q", symlinkRule.Args["fromPath"])
		}
	}
}

func TestBundleLibrary_NoRedirect_Dependency(t *testing.T) {
	t.Parallel()
	ctx := testCc(t, `
	cc_library {
		name: "libfoo",
		srcs: ["foo.c"],
		target_bundle: "libbundle",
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

	// Verify that libbar depends on libbundle for installation
	libbar := ctx.ModuleForTests(t, "libbar", "android_arm64_armv8-a_shared").ModuleProxy()
	found := false
	ctx.VisitDirectDepsProxiesWithTags(libbar, func(dep blueprint.ModuleProxy, tag blueprint.DependencyTag) {
		if dep.Name() == "libbundle" {
			if android.IsInstallDepNeededTag(tag) {
				found = true
			}
		}
	})
	if !found {
		t.Errorf("expected libbar to depend on libbundle with an installation dependency tag")
	}
}

func TestBundleLibrary_Stem(t *testing.T) {
	t.Parallel()
	ctx := testCc(t, `
	cc_library {
		name: "libfoo",
		srcs: ["foo.c"],
		stem: "libfoo_alt",
		target_bundle: "libbundle",
	}

	cc_library_bundle {
		name: "libbundle",
		bundled_libs: ["libfoo"],
		redirect_to_bundle: false,
	}`)

	libbundle := ctx.ModuleForTests(t, "libbundle", "android_arm64_armv8-a_shared")

	// Verify the symlink name follows the stem property
	found := false
	for _, p := range libbundle.AllOutputs() {
		if strings.HasSuffix(p, "bundles/libfoo_alt.so") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected output bundles/libfoo_alt.so, but not found in %v", libbundle.AllOutputs())
	}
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
		target_bundle: "libbundle",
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
		target_bundle: "libbundle",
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

	// Verify that libbundle depends on libexternal
	libbundle := ctx.ModuleForTests(t, "libbundle", "android_arm64_armv8-a_shared").ModuleProxy()
	found := false
	ctx.VisitDirectDepsProxiesWithTags(libbundle, func(dep blueprint.ModuleProxy, tag blueprint.DependencyTag) {
		if dep.Name() == "libexternal" {
			if IsSharedDepTag(tag) {
				found = true
			}
		}
	})
	if !found {
		t.Errorf("expected libbundle to depend on libexternal")
	}
}

func TestBundleLibrary_IncludeDir(t *testing.T) {
	t.Parallel()
	ctx := android.GroupFixturePreparers(
		prepareForCcTest,
		android.MockFS{
			"user/Android.bp": []byte(`
				cc_binary {
					name: "user",
					srcs: ["user.c"],
					shared_libs: ["libfoo"],
					system_shared_libs: [],
				}
			`),
			"bundle/Android.bp": []byte(`
				cc_library_bundle {
					name: "libbundle",
					bundled_libs: ["libfoo", "libbar"],
					redirect_to_bundle: true,
					system_shared_libs: [],
					split_all_variants: true,
				}
			`),
			"foo/Android.bp": []byte(`
				cc_library {
					name: "libfoo",
					target_bundle: "libbundle",
					export_include_dirs: ["inc"],
					system_shared_libs: [],
					split_all_variants: true,
				}
			`),
			"bar/Android.bp": []byte(`
				cc_library {
					name: "libbar",
					target_bundle: "libbundle",
					export_include_dirs: ["inc"],
					system_shared_libs: [],
					split_all_variants: true,
				}
			`),
		}.AddToFixture(),
	).RunTest(t).TestContext

	user := ctx.ModuleForTests(t, "user", "android_arm64_armv8-a")
	userCcRule := user.Rule("cc")
	userCcFlags := userCcRule.Args["cFlags"]
	android.AssertStringDoesContain(t, "should include foo/inc", userCcFlags, "-Ifoo/inc")
	android.AssertStringDoesNotContain(t, "should not include bar/inc", userCcFlags, "-Ibar/inc")
}

func TestBundleLibrary_ReExportFromBundledLibs(t *testing.T) {
	t.Parallel()
	ctx := android.GroupFixturePreparers(
		prepareForCcTest,
		android.MockFS{
			"user/Android.bp": []byte(`
				cc_binary {
					name: "user",
					srcs: ["user.c"],
					shared_libs: ["libfoo"],
					system_shared_libs: [],
				}
			`),
			"bundle/Android.bp": []byte(`
				cc_library_bundle {
					name: "libbundle",
					bundled_libs: ["libbar"],
					redirect_to_bundle: true,
					system_shared_libs: [],
					split_all_variants: true,
				}
			`),
			"foo/Android.bp": []byte(`
				cc_library {
					name: "libfoo",
					srcs: ["foo.c"],
					export_include_dirs: ["inc"],
					shared_libs: ["libbar"],
					export_shared_lib_headers: ["libbar"],
					system_shared_libs: [],
					split_all_variants: true,
				}
			`),
			"bar/Android.bp": []byte(`
				cc_library {
					name: "libbar",
					srcs: ["bar.c"],
					target_bundle: "libbundle",
					export_include_dirs: ["inc"],
					system_shared_libs: [],
					split_all_variants: true,
				}
			`),
		}.AddToFixture(),
	).RunTest(t).TestContext

	// user should get libbar via libfoo:
	//
	// user --> libfoo ----------> libbar
	//                 shared_libs
	//                  re-export
	//
	// libfoo should re-export the libbar's include_dirs even when it's replaced
	// with a bundle.
	user := ctx.ModuleForTests(t, "user", "android_arm64_armv8-a")
	userCcRule := user.Rule("cc")
	userCcFlags := userCcRule.Args["cFlags"]
	android.AssertStringDoesContain(t, "should include bar/inc", userCcFlags, "-Ibar/inc")
}

func TestHeaderLibDependencyOnBundledLib(t *testing.T) {
	t.Parallel()

	testCc(t, `
		cc_library_headers {
			name: "libheader",
			shared_libs: ["libfoo"],
		}
		cc_library {
			name: "libfoo",
			target_bundle: "libbundle",
		}
		cc_library {
			name: "libbar",
			target_bundle: "libbundle",
			shared_libs: ["libother"],
		}
		cc_library_bundle {
			name: "libbundle",
			bundled_libs: ["libfoo", "libbar"],
			shared_libs: ["libother"],
			redirect_to_bundle: true,
		}
		cc_library {
			name: "libother",
			header_libs: ["libheader"],
		}
	`)

	ctx := testCc(t, `
		cc_library_headers {
			name: "libheader",
			shared_libs: ["libfoo"],
		}
		cc_library {
			name: "libfoo",
			target_bundle: "libbundle",
		}
		cc_library_bundle {
			name: "libbundle",
			bundled_libs: ["libfoo"],
			redirect_to_bundle: false,
		}
		cc_library {
			name: "libuser",
			header_libs: ["libheader"],
		}
	`)

	// Verify that libuser does NOT depend on libbundle for installation
	libuser := ctx.ModuleForTests(t, "libuser", "android_arm64_armv8-a_static").ModuleProxy()
	found := false
	ctx.VisitDirectDepsProxiesWithTags(libuser, func(dep blueprint.ModuleProxy, tag blueprint.DependencyTag) {
		if dep.Name() == "libbundle" {
			if android.IsInstallDepNeededTag(tag) {
				found = true
			}
		}
	})
	if found {
		t.Errorf("expected libuser NOT to depend on libbundle with an installation dependency tag")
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
			target_bundle: "libbundle",
		}

		cc_library {
			name: "libbar",
			srcs: ["bar.c"],
			system_shared_libs: [],
			split_all_variants: true,
			target_bundle: "libbundle",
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
			target_bundle: "libbundle",
		}

		cc_library {
			name: "libbar",
			srcs: ["bar.c"],
			system_shared_libs: [],
			split_all_variants: true,
			target_bundle: "libbundle",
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

func TestStaticVariantPrivateToBundle(t *testing.T) {
	t.Parallel()
	testCc(t, `
		cc_library_bundle {
			name: "libbundle",
			bundled_libs: ["libfoo"],
		}

		cc_library {
			name: "libfoo",
			static: {
				private_to_bundle: true,
			},
			target_bundle: "libbundle",
		}
	`)

	prepareForCcTest.
		ExtendWithErrorHandler(android.FixtureExpectsAtLeastOneErrorMatchingPattern(`static variant of "libfoo" is private`)).
		RunTestWithBp(t, `
		cc_library {
			name: "libother",
			static_libs: ["libfoo"],
		}

		cc_library {
			name: "libfoo",
			static: {
				private_to_bundle: true,
			},
			target_bundle: "libbundle",
		}
	`)
}
