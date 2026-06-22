// Copyright (C) 2026 The Android Open Source Project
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

package fsgen

import (
	"fmt"
	"strings"

	"android/soong/android"
	"android/soong/filesystem"
	"android/soong/genrule"
	"github.com/google/blueprint/proptools"
)

type genruleOutProps struct {
	Out []string
}

type genruleCmdProps struct {
	Cmd               proptools.Configurable[string]
	Tools             []string
	Srcs              proptools.Configurable[[]string]
	Device_first_srcs proptools.Configurable[[]string]
}

type genruleDistProps struct {
	Dist android.Dist
}

type desktopGenruleParams struct {
	name            string
	srcs            []string
	deviceFirstSrcs []string
	tools           []string
	out             string
	cmd             string
	distTargets     []string
	distDest        *string
	phony           string
}

func createDesktopGenrule(ctx android.LoadHookContext, params desktopGenruleParams, generatedModules *[]filesystem.DesktopImageProperties) {
	bpOutProps := &genruleOutProps{
		Out: []string{params.out},
	}
	bpCmdProps := &genruleCmdProps{
		Cmd:               proptools.NewSimpleConfigurable(params.cmd),
		Tools:             params.tools,
		Srcs:              proptools.NewSimpleConfigurable(params.srcs),
		Device_first_srcs: proptools.NewSimpleConfigurable(params.deviceFirstSrcs),
	}

	var props []interface{}
	props = append(props, &struct{ Name *string }{Name: proptools.StringPtr(params.name)})
	props = append(props, bpOutProps)
	props = append(props, bpCmdProps)

	if len(params.distTargets) > 0 && !ctx.Config().KatiEnabled() {
		distProps := &genruleDistProps{}
		distProps.Dist.Targets = params.distTargets
		distProps.Dist.Dest = params.distDest
		props = append(props, distProps)
	}

	ctx.CreateModule(genrule.GenRuleFactory, props...)

	if params.phony != "" && generatedModules != nil {
		*generatedModules = append(*generatedModules, filesystem.DesktopImageProperties{
			Module: proptools.StringPtr(params.name),
			Phony:  proptools.StringPtr(params.phony),
			Dest:   proptools.StringPtr(params.out),
		})
	}
}

func createDesktopImages(ctx android.LoadHookContext, partitions allGeneratedPartitionData) []filesystem.DesktopImageProperties {
	if ctx.Config().KatiEnabled() {
		return nil
	}

	partitionVars := ctx.Config().ProductVariables().PartitionVarsForSoongMigrationOnlyDoNotUse
	if !partitionVars.PackDesktopFilesystemImages {
		return nil
	}

	deviceName := ctx.Config().DeviceProduct()

	var generatedModules []filesystem.DesktopImageProperties

	// Common setup
	layoutDir := "//vendor/google/desktop/layout"
	commonTools := []string{
		"pack_image",
		"sgdisk",
		"mkuserimg_mke2fs",
		"mke2fs",
		"e2fsdroid",
		"dump.erofs",
		"fsck.erofs",
		layoutDir + ":partition-common-host",
		layoutDir + ":partition-common-sgdisk-host",
		layoutDir + ":partition-script-host",
	}

	// Construct partition flags and deps dynamically
	var partitionFlags []string
	var desktopPartitions []string

	addPartition := func(partitionType string, flagName string, enabled bool) {
		if !enabled {
			return
		}
		moduleName := partitions.nameForType(partitionType)
		if moduleName == "" {
			moduleName = generatedModuleNameForPartition(ctx.Config(), partitionType)
		}
		partitionFlags = append(partitionFlags, fmt.Sprintf("%s $(location :%s)", flagName, moduleName))
		desktopPartitions = append(desktopPartitions, ":"+moduleName)
	}

	addPartition("super", "--super_image", buildingSuperImage(partitionVars))
	addPartition("boot", "--boot_image", buildingBootImage(partitionVars))
	addPartition("init_boot", "--init_boot_image", buildingInitBootImage(partitionVars))
	addPartition("vendor_boot", "--vendor_boot_image", buildingVendorBootImage(partitionVars))
	addPartition("vbmeta", "--vbmeta_image", partitionVars.BuildingVbmetaImage && partitionVars.BoardAvbEnable)
	addPartition("dtbo", "--dtbo_image", getDtboModuleName(ctx) != "")

	if partitionVars.BoardUsesPvmfwImage {
		pvmfwImage := "pvmfw_img"
		if partitionVars.BoardPvmfwImagePrebuilt != "" {
			pvmfwImage = partitionVars.BoardPvmfwImagePrebuilt
		}
		partitionFlags = append(partitionFlags, fmt.Sprintf("--pvmfw_image $(location :%s)", pvmfwImage))
		desktopPartitions = append(desktopPartitions, ":"+pvmfwImage)
	}

	desktopPartitionFlagsStr := strings.Join(partitionFlags, " ") + " "

	// 1. Pack Image
	packImageName := generatedModuleName(ctx.Config(), "desktop_image")
	createDesktopGenrule(ctx, desktopGenruleParams{
		name:            packImageName,
		deviceFirstSrcs: desktopPartitions,
		tools:           commonTools,
		out:             "android-desktop_image.bin",
		cmd:             "$(location pack_image) --noarchive " + desktopPartitionFlagsStr + " --out_dir $(genDir)",
		phony:           "pack-image",
	}, &generatedModules)

	// 2. Pack Image Archive (depends on Pack Image)
	createDesktopGenrule(ctx, desktopGenruleParams{
		name:        generatedModuleName(ctx.Config(), "desktop_image_archive"),
		srcs:        []string{":" + packImageName},
		out:         "android-desktop_image.bin.gz",
		cmd:         "gzip -c $(in) > $(out)",
		distTargets: []string{"dist_files"},
		phony:       "pack-image-archive",
	}, &generatedModules)

	// Desktop Recovery Image Generation
	if partitionVars.ProductBuildDesktopRecoveryImage {
		firmwareModule := "desktop-firmware-squashfs"
		if partitionVars.DesktopFirmwareModule != "" {
			firmwareModule = partitionVars.DesktopFirmwareModule
		}
		if partitionVars.DesktopFirmwareModuleRecoveryIntercept != "" {
			firmwareModule = partitionVars.DesktopFirmwareModuleRecoveryIntercept
		}

		recoveryKernelModule := deviceName + "-recovery-kernel"

		recoveryPartitions := desktopPartitions

		recoveryCmdPrefix := ""
		recoveryCmdPrefix = "mkdir -p out && cp $(location :" + recoveryKernelModule + ") out/recovery-kernel && "

		recoveryCmd := recoveryCmdPrefix +
			"$(location pack_image) " +
			"--recovery " +
			"--experimental " +
			"--noarchive " +
			"--firmware $(location :" + firmwareModule + ") " +
			"--partition-image $(location " + layoutDir + ":gen-partition-image) " +
			desktopPartitionFlagsStr +
			"--out_dir $(genDir)"

		recoveryInputs := []string{
			":" + firmwareModule,
			":" + recoveryKernelModule,
			layoutDir + ":gen-partition-image",
		}

		recoveryTools := append([]string{}, commonTools...)
		recoveryTools = append(recoveryTools, layoutDir+":recovery-partition-script-host")

		// 3. Pack Recovery Image
		packRecoveryImageName := generatedModuleName(ctx.Config(), "desktop_recovery_image")
		createDesktopGenrule(ctx, desktopGenruleParams{
			name:            packRecoveryImageName,
			srcs:            recoveryInputs,
			deviceFirstSrcs: recoveryPartitions,
			tools:           recoveryTools,
			out:             "android-desktop_recovery_image.bin",
			cmd:             recoveryCmd,
			phony:           "pack-recovery-image",
		}, &generatedModules)

		// 4. Pack Recovery Image Archive (zstd)
		createDesktopGenrule(ctx, desktopGenruleParams{
			name:        generatedModuleName(ctx.Config(), "desktop_recovery_image_archive"),
			srcs:        []string{":" + packRecoveryImageName},
			tools:       []string{"zstd"},
			out:         "android-desktop_recovery_image.bin.zst",
			cmd:         "$(location zstd) -T0 -19 -fk $(in) -o $(out)",
			distTargets: []string{"dist_files"},
			phony:       "pack-recovery-image-archive",
		}, &generatedModules)

		// 5. Pack Recovery Image Archive Zip
		createDesktopGenrule(ctx, desktopGenruleParams{
			name:        generatedModuleName(ctx.Config(), "desktop_recovery_image_archive_zip"),
			srcs:        []string{":" + packRecoveryImageName},
			tools:       []string{"soong_zip"},
			out:         "android-desktop_recovery_image.bin.zip",
			cmd:         "$(location soong_zip) -o $(out) -f $(in)",
			distTargets: []string{"dist_files"},
			distDest:    proptools.StringPtr("recovery_util/recovery.zip"),
			phony:       "pack-recovery-image-archive-zip",
		}, &generatedModules)

		// Insecure Recovery Image (depends on Recovery Image)
		if partitionVars.BoardAvbDebugKeyPath != "" {
			// vendor_boot-insecure
			vendorBootInsecureName := generatedModuleName(ctx.Config(), "vendor_boot_insecure")
			vendorBootModule := partitions.nameForType("vendor_boot")
			if vendorBootModule != "" {
				createDesktopGenrule(ctx, desktopGenruleParams{
					name:            vendorBootInsecureName,
					deviceFirstSrcs: []string{":" + vendorBootModule},
					tools:           []string{"unpack_bootimg", "mkbootimg", "avbtool"},
					out:             "vendor_boot-insecure.img",
					cmd: "mkdir -p $(genDir)/unpack && " +
						"$(location unpack_bootimg) --boot_img $(in) --out $(genDir)/unpack --format=mkbootimg -0 > $(genDir)/unpack/mkbootimg_args && " +
						"sed -i -z '/^--vendor_cmdline$$/ { n; s/^/androidboot.insecure=1 / }' $(genDir)/unpack/mkbootimg_args && " +
						"xargs -0 $(location mkbootimg) --vendor_boot $(out) < $(genDir)/unpack/mkbootimg_args && " +
						"SIZE=$$(stat -c %s $(in)) && " +
						"$(location avbtool) add_hash_footer --image $(out) --partition_name vendor_boot --partition_size $$SIZE",
				}, &generatedModules)

				// vbmeta-insecure
				vbmetaInsecureName := generatedModuleName(ctx.Config(), "vbmeta_insecure")
				vbmetaModule := partitions.nameForType("vbmeta")
				if vbmetaModule != "" {
					fsGenState := ctx.Config().Get(fsGenStateOnceKey).(*FsGenState)
					keyFilegroup := fsGenState.avbKeyFilegroups[partitionVars.BoardAvbDebugKeyPath]
					keyDep := partitionVars.BoardAvbDebugKeyPath
					if keyFilegroup != "" {
						keyDep = ":" + keyFilegroup
					}

					createDesktopGenrule(ctx, desktopGenruleParams{
						name:            vbmetaInsecureName,
						srcs:            []string{keyDep, ":" + vendorBootInsecureName},
						deviceFirstSrcs: []string{":" + vbmetaModule},
						tools:           []string{"avbtool"},
						out:             "vbmeta-insecure.img",
						cmd: "$(location avbtool) update_partition_descriptor " +
							"--image $(location :" + vbmetaModule + ") " +
							"--partition_image $(location :" + vendorBootInsecureName + ") " +
							"--output $(out) " +
							"--key $(location " + keyDep + ") " +
							" --algorithm SHA256_RSA4096",
					}, &generatedModules)

					// 6. Pack Insecure Recovery Image
					packInsecureRecoveryImageName := generatedModuleName(ctx.Config(), "desktop_insecure_recovery_image")
					createDesktopGenrule(ctx, desktopGenruleParams{
						name: packInsecureRecoveryImageName,
						srcs: []string{
							":" + packRecoveryImageName,
							":" + vendorBootInsecureName,
							":" + vbmetaInsecureName,
						},
						tools: []string{"update-partition-host", "sgdisk"},
						out:   "android-desktop_insecure_recovery_image.bin",
						cmd: "cp $(location :" + packRecoveryImageName + ") $(out) && " +
							"SGDISK=$(location sgdisk) $(location update-partition-host) vendor_boot_a $(out) $(location :" + vendorBootInsecureName + ") && " +
							"SGDISK=$(location sgdisk) $(location update-partition-host) vbmeta_a $(out) $(location :" + vbmetaInsecureName + ")",
						phony: "pack-insecure-recovery-image",
					}, &generatedModules)

					// 7. Pack Insecure Recovery Image Archive (zstd)
					createDesktopGenrule(ctx, desktopGenruleParams{
						name:        generatedModuleName(ctx.Config(), "desktop_insecure_recovery_image_archive"),
						srcs:        []string{":" + packInsecureRecoveryImageName},
						tools:       []string{"zstd"},
						out:         "android-desktop_insecure_recovery_image.bin.zst",
						cmd:         "$(location zstd) -T0 -19 -fk $(in) -o $(out)",
						distTargets: []string{"dist_files"},
						phony:       "pack-insecure-recovery-image-archive",
					}, &generatedModules)
				}
			}
		}
	}

	// Desktop Migration Image Generation
	if partitionVars.AndroidDesktopMigrationImage {
		// 8. Pack Migration Image
		packMigrationImageName := generatedModuleName(ctx.Config(), "desktop_migration_image")
		migrationTools := append([]string{}, commonTools...)
		migrationTools[0] = "pack_migration_image"

		createDesktopGenrule(ctx, desktopGenruleParams{
			name:            packMigrationImageName,
			deviceFirstSrcs: desktopPartitions,
			tools:           migrationTools,
			out:             "android-desktop_migration_image.bin",
			cmd:             "$(location pack_migration_image) --noarchive " + desktopPartitionFlagsStr + " --out_dir $(genDir)",
			phony:           "pack-migration-image",
		}, &generatedModules)

		// 9. Pack Migration Image Archive (zstd)
		createDesktopGenrule(ctx, desktopGenruleParams{
			name:        generatedModuleName(ctx.Config(), "desktop_migration_image_archive"),
			srcs:        []string{":" + packMigrationImageName},
			tools:       []string{"zstd"},
			out:         "android-desktop_migration_image.bin.zst",
			cmd:         "$(location zstd) -T0 -19 -fk $(in) -o $(out)",
			distTargets: []string{"dist_files"},
			phony:       "pack-migration-image-archive",
		}, &generatedModules)
	}

	return generatedModules
}
