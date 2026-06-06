#!/bin/bash -eu

set -o pipefail

# Tests of Soong functionality

source "$(dirname "$0")/lib.sh"

function test_m_clean_works {
  setup

  mkdir -p out/some_directory
  touch out/some_directory/some_file

  run_soong clean
}

function test_cipd_only_mode_works {
  setup

  mkdir cipd_only_test
  cat >cipd_only_test/Android.bp <<EOF
python_binary_host {
  name: "test_python_binary",
  srcs: ["main.py"],
}

cipd_package {
  name: "cipd_package1",
  package_prefix: "android/prebuilts/package1",
  package_suffix: "foo",
  version: "version1",
  files: [
    "package1_file1",
    "package1_file2",
  ],
  resolved_versions_file: "cipd.versions",
}
EOF

  echo "" > cipd_only_test/cipd.versions
  echo "" > cipd_only_test/main.py


  SOONG_CIPD_ONLY_MODE=true run_ninja cipd_manifest

  grep -q android/prebuilts/package1 out/soong/cipd_manifest/cipd_packages.json || (echo Could not find package1 in cipd_packages.json >&2 && exit 1)
  ! grep -q test_python_binary out/soong/*.ninja || (echo Found test_python_binary in ninja files >&2 && exit 1)
}

scan_and_run_tests