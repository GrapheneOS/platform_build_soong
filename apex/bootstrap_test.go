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

package apex

import (
	"testing"
)

func TestBootstrapCantUseApexLibs(t *testing.T) {
	t.Parallel()
	testApexError(t, `module "mybin" variant "android_arm64_armv8-a": bootstrap modules cannot use libraries provided by APEXes; they are not available before APEXes are mounted: mybin -> mylib_in_apex`, `
		apex {
			name: "myapex",
			key: "myapex.key",
			native_shared_libs: ["mylib_in_apex"],
			updatable: false,
		}

		apex_key {
			name: "myapex.key",
			public_key: "testkey.avbpubkey",
			private_key: "testkey.pem",
		}

		cc_library {
			name: "mylib_in_apex",
			srcs: ["mylib.cpp"],
			apex_available: ["myapex"],
			stubs: {
				symbol_file: "mylib.map.txt",
			},
		}

		cc_binary {
			name: "mybin",
			srcs: ["mylib.cpp"],
			bootstrap: true,
			shared_libs: ["mylib_in_apex"],
		}
	`)
}

func TestBootstrapCantUseApexLibsTransitive(t *testing.T) {
	t.Parallel()
	testApexError(t, `module "mybin" variant "android_arm64_armv8-a": bootstrap modules cannot use libraries provided by APEXes; they are not available before APEXes are mounted: mybin -> libfoo -> mylib_in_apex`, `
		apex {
			name: "myapex",
			key: "myapex.key",
			native_shared_libs: ["mylib_in_apex"],
			updatable: false,
		}

		apex_key {
			name: "myapex.key",
			public_key: "testkey.avbpubkey",
			private_key: "testkey.pem",
		}

		cc_library {
			name: "mylib_in_apex",
			srcs: ["mylib.cpp"],
			apex_available: ["myapex"],
			stubs: {
				symbol_file: "mylib.map.txt",
			},
		}

		cc_library {
			name: "libfoo",
			srcs: ["mylib.cpp"],
			shared_libs: ["mylib_in_apex"],
		}

		cc_binary {
			name: "mybin",
			srcs: ["mylib.cpp"],
			bootstrap: true,
			shared_libs: ["libfoo"],
		}
	`)
}

func TestBootstrapCanUseLlndkLibs(t *testing.T) {
	t.Parallel()
	testApex(t, `
		cc_library {
			name: "libllndk",
			srcs: ["mylib.cpp"],
			llndk: {
				symbol_file: "libllndk.map.txt",
			},
		}

		cc_binary {
			name: "mybin",
			srcs: ["mylib.cpp"],
			bootstrap: true,
			shared_libs: ["libllndk"],
		}
	`)
}

func TestBootstrapCantUseApexLibs_BundleTransitive(t *testing.T) {
	t.Parallel()
	testApexError(t, `module "mybin" variant "android_arm64_armv8-a": bootstrap modules cannot use libraries provided by APEXes; they are not available before APEXes are mounted: mybin -> libbundle -> libapex`, `
		cc_library {
			name: "libbundledA",
			srcs: ["mylib.cpp"],
			target_bundle: "libbundle",
		}

		cc_library {
			name: "libbundledB",
			srcs: ["mylib.cpp"],
			target_bundle: "libbundle",
			shared_libs: ["libapex"],
		}

		cc_library_bundle {
			name: "libbundle",
			bundled_libs: ["libbundledA", "libbundledB"],
			redirect_to_bundle: false,
			shared_libs: ["libapex"],
		}

		cc_library {
			name: "libapex",
			srcs: ["mylib.cpp"],
			stubs: {
				symbol_file: "libapex.map.txt",
			},
			apex_available: ["myapex"],
		}

		cc_binary {
			name: "mybin",
			srcs: ["mylib.cpp"],
			bootstrap: true,
			shared_libs: ["libbundledA"],
		}

		apex {
			name: "myapex",
			native_shared_libs: ["libapex"],
			key: "myapex.key",
			updatable: false,
		}

		apex_key {
			name: "myapex.key",
			public_key: "testkey.avbpubkey",
			private_key: "testkey.pem",
		}
	`)
}

func TestBootstrapCantUseMovedToApexLlndkLibs(t *testing.T) {
	t.Parallel()
	testApexError(t, `module "mybin" variant "android_vendor_arm64_armv8-a": bootstrap modules cannot use libraries provided by APEXes; they are not available before APEXes are mounted: mybin -> libllndk`, `
		cc_library {
			name: "libllndk",
			srcs: ["mylib.cpp"],
			llndk: {
				symbol_file: "libllndk.map.txt",
				moved_to_apex: true,
			},
			stubs: {
				symbol_file: "libllndk.map.txt",
			},
			apex_available: ["myapex"],
		}

		cc_binary {
			name: "mybin",
			srcs: ["mylib.cpp"],
			bootstrap: true,
			vendor: true,
			shared_libs: ["libllndk"],
		}
	`)
}
