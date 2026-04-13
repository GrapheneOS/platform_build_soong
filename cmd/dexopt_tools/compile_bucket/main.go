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

// Executes the dex2oat commands for a specific bucket of APKs.
// It sets up a temporary sandboxed environment by extracting the common ART context
// and the bucket-specific dependencies. After running the compilation commands
// specified in the commands.json manifest, it packages the resulting .odex, .vdex,
// and .art files into a single output zip.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"android/soong/third_party/zip"
	soong_zip "android/soong/zip"
)

var (
	commonZip   = flag.String("common-zip", "", "Common ART context zip.")
	bucketZip   = flag.String("bucket-zip", "", "Bucket-specific dependency zip.")
	outZip      = flag.String("out-zip", "", "Output zip for compilation results.")
	dex2oatPath = flag.String("dex2oat-path", "", "Path to the dex2oat binary.")
)

type Manifest struct {
	Commands []Command `json:"commands"`
}

type Command struct {
	OutDir string   `json:"out_dir"`
	Args   []string `json:"args"`
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func extractZip(zipPath string, destDir string) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		log.Fatalf("failed to open file %s: %v", zipPath, err)
	}
	defer r.Close()

	for _, f := range r.File {
		if filepath.IsAbs(f.Name) {
			log.Fatalf("absolute path in zip: %s", f.Name)
		}
		fpath := filepath.Join(destDir, f.Name)

		if f.FileInfo().IsDir() {
			must(os.MkdirAll(fpath, 0755))
			continue
		}

		must(os.MkdirAll(filepath.Dir(fpath), 0755))

		out, err := os.OpenFile(fpath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
		if err != nil {
			log.Fatalf("failed to open output file %s: %v", fpath, err)
		}
		defer out.Close()

		rc, err := f.Open()
		if err != nil {
			log.Fatal(err)
		}
		defer rc.Close()

		_, err = io.Copy(out, rc)
		if err != nil {
			log.Fatal(err)
		}
	}
}

func main() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options]\n", os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()

	if *commonZip == "" || *bucketZip == "" || *outZip == "" || *dex2oatPath == "" {
		flag.Usage()
		log.Fatal("missing required arguments")
	}

	stagingDir, err := os.MkdirTemp("", "compile_bucket_*")
	if err != nil {
		log.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(stagingDir)

	extractZip(*bucketZip, stagingDir)

	manifestPath := filepath.Join(stagingDir, "commands.json")
	if _, err := os.Stat(manifestPath); os.IsNotExist(err) {
		createEmptyZip(*outZip)
		return
	}

	manifestData, err := os.ReadFile(manifestPath)
	if err != nil {
		log.Fatal(err)
	}

	var manifest Manifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		log.Fatalf("failed to parse commands.json: %v", err)
	}

	extractZip(*commonZip, stagingDir)

	absDex2oatPath, err := filepath.Abs(*dex2oatPath)
	if err != nil {
		log.Fatalf("failed to get absolute path for dex2oat: %v", err)
	}

	for _, cmd := range manifest.Commands {
		outDirPath := filepath.Join(stagingDir, cmd.OutDir)
		must(os.MkdirAll(outDirPath, 0755))

		execCmd := exec.Command(absDex2oatPath, cmd.Args...)
		execCmd.Dir = stagingDir
		execCmd.Stdout = os.Stdout
		execCmd.Stderr = os.Stderr

		must(execCmd.Run())
	}

	var outputFiles []string
	must(filepath.Walk(stagingDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}

		relPath, err := filepath.Rel(stagingDir, path)
		if err != nil {
			return err
		}
		// Only collect files generated in an "oat/" directory to avoid packaging inputs.
		if strings.Contains(filepath.ToSlash(relPath), "/oat/") {
			if strings.HasSuffix(info.Name(), ".odex") || strings.HasSuffix(info.Name(), ".vdex") || strings.HasSuffix(info.Name(), ".art") {
				outputFiles = append(outputFiles, relPath)
			}
		}
		return nil
	}))

	if len(outputFiles) > 0 {
		writeOutputZip(*outZip, stagingDir, outputFiles)
	} else {
		createEmptyZip(*outZip)
	}
}

func writeOutputZip(outPath string, stagingDir string, outputFiles []string) {
	builder := soong_zip.NewFileArgsBuilder().SourcePrefixToStrip(stagingDir)
	for _, relPath := range outputFiles {
		builder.File(filepath.Join(stagingDir, relPath))
	}

	err := soong_zip.Zip(soong_zip.ZipArgs{
		FileArgs:         builder.FileArgs(),
		OutputFilePath:   outPath,
		WriteIfChanged:   true,
		NumParallelJobs:  runtime.NumCPU(),
		CompressionLevel: 5,
		StoreSymlinks:    true,
	})
	if err != nil {
		log.Fatalf("failed to create zip %s: %v", outPath, err)
	}
}

func createEmptyZip(path string) {
	err := soong_zip.Zip(soong_zip.ZipArgs{
		OutputFilePath:   path,
		WriteIfChanged:   true,
		NumParallelJobs:  runtime.NumCPU(),
		CompressionLevel: 5,
		StoreSymlinks:    true,
	})
	if err != nil {
		log.Fatalf("failed to create empty out zip: %v", err)
	}
}
