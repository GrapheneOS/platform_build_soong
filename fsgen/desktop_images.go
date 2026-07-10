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
		targets := append([]string(nil), params.distTargets...)
		if params.phony != "" {
			targets = append(targets, params.phony)
		}
		distProps := &genruleDistProps{}
		distProps.Dist.Targets = targets
		distProps.Dist.Dest = params.distDest
		props = append(props, distProps)
	}

	ctx.CreateModuleInDirectory(genrule.GenRuleFactory, ".", props...)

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
	var desktopPartitions filesystem.DesktopPartitionsProperties

	setPartition := func(partitionType string, enabled bool, dest **string) {
		if !enabled {
			return
		}
		modName := partitions.nameForType(partitionType)
		if modName == "" {
			modName = generatedModuleNameForPartition(ctx.Config(), partitionType)
		}
		*dest = proptools.StringPtr(":" + modName)
	}

	setPartition("super", buildingSuperImage(partitionVars) || partitionVars.ProductUseDynamicPartitions, &desktopPartitions.Super)
	setPartition("boot", buildingBootImage(partitionVars) || partitions.nameForType("boot") != "", &desktopPartitions.Boot)
	setPartition("init_boot", buildingInitBootImage(partitionVars), &desktopPartitions.Init_boot)
	setPartition("vendor_boot", buildingVendorBootImage(partitionVars), &desktopPartitions.Vendor_boot)
	setPartition("vbmeta", partitionVars.BuildingVbmetaImage && partitionVars.BoardAvbEnable, &desktopPartitions.Vbmeta)
	setPartition("pvmfw", partitionVars.BoardUsesPvmfwImage, &desktopPartitions.Pvmfw)
	setPartition("dtbo", android.InList("dtbo", partitionVars.AbOtaPartitions), &desktopPartitions.Dtbo)

	for _, pType := range partitions.types() {
		if strings.HasPrefix(pType, "ota_recovery_") {
			if modName := partitions.nameForType(pType); modName != "" {
				desktopPartitions.Ota_recovery = proptools.StringPtr(":" + modName)
			}
		}
	}

	var generatedModules []filesystem.DesktopImageProperties
	visibilityProps := &struct{ Visibility []string }{Visibility: []string{"//visibility:public"}}

	// 1. Pack Image
	packImageName := generatedModuleName(ctx.Config(), "desktop_image")
	ctx.CreateModule(
		filesystem.DesktopImageFactory,
		&struct{ Name *string }{Name: proptools.StringPtr(packImageName)},
		&filesystem.DesktopImageModuleProperties{
			Type:       proptools.StringPtr("main"),
			Partitions: desktopPartitions,
			Out:        proptools.StringPtr("android-desktop_image.bin"),
		},
		visibilityProps,
	)
	generatedModules = append(generatedModules, filesystem.DesktopImageProperties{
		Module: proptools.StringPtr(packImageName),
		Phony:  proptools.StringPtr("pack-image"),
		Dest:   proptools.StringPtr("android-desktop_image.bin"),
	})

	// 2. Pack Image Archive (depends on Pack Image)
	createDesktopGenrule(ctx, desktopGenruleParams{
		name:            generatedModuleName(ctx.Config(), "desktop_image_archive"),
		deviceFirstSrcs: []string{":" + packImageName},
		out:             "android-desktop_image.bin.gz",
		cmd:             "gzip -c $(in) > $(out)",
		distTargets:     []string{"dist_files"},
		phony:           "pack-image-archive",
	}, &generatedModules)

	firmwareModule := partitionVars.DesktopFirmwareModule
	if partitionVars.DesktopFirmwareModuleRecoveryIntercept != "" {
		firmwareModule = partitionVars.DesktopFirmwareModuleRecoveryIntercept
	}

	if partitionVars.ProductBuildDesktopRecoveryImage {
		if firmwareModule == "" {
			ctx.ModuleErrorf("ProductBuildDesktopRecoveryImage is enabled but firmware partition module is missing")
			return nil
		}

		// 3. Pack Recovery Image
		packRecoveryImageName := generatedModuleName(ctx.Config(), "desktop_recovery_image")
		ctx.CreateModule(
			filesystem.DesktopRecoveryImageFactory,
			&struct{ Name *string }{Name: proptools.StringPtr(packRecoveryImageName)},
			&filesystem.DesktopRecoveryImageProperties{
				Firmware_module: proptools.StringPtr(":" + firmwareModule),
				Algorithm:       proptools.StringPtr("SHA256_RSA8192"),
				Key:             proptools.StringPtr(":desktop-testkey-recovery-rsa8192"),
				Partitions:      desktopPartitions,
				Partition_image: proptools.StringPtr(":gen-partition-image"),
				Out:             proptools.StringPtr("android-desktop_recovery_image.bin"),
				Experimental:    proptools.BoolPtr(true),
			},
			visibilityProps,
		)
		generatedModules = append(generatedModules, filesystem.DesktopImageProperties{
			Module: proptools.StringPtr(packRecoveryImageName),
			Phony:  proptools.StringPtr("pack-recovery-image"),
			Dest:   proptools.StringPtr("android-desktop_recovery_image.bin"),
		})

		// 4. Pack Recovery Image Archive (zstd)
		createDesktopGenrule(ctx, desktopGenruleParams{
			name:            generatedModuleName(ctx.Config(), "desktop_recovery_image_archive"),
			deviceFirstSrcs: []string{":" + packRecoveryImageName},
			tools:           []string{"zstd"},
			out:             "android-desktop_recovery_image.bin.zst",
			cmd:             "$(location zstd) -T0 -19 -cfk $(in) > $(out)",
			distTargets:     []string{"dist_files"},
			phony:           "pack-recovery-image-archive",
		}, &generatedModules)

		// 5. Pack Recovery Image Archive Zip
		createDesktopGenrule(ctx, desktopGenruleParams{
			name:            generatedModuleName(ctx.Config(), "desktop_recovery_image_archive_zip"),
			deviceFirstSrcs: []string{":" + packRecoveryImageName},
			tools:           []string{"soong_zip"},
			out:             "android-desktop_recovery_image.bin.zip",
			cmd:             "$(location soong_zip) -j -o $(out) -f $(in)",
			distTargets:     []string{"dist_files"},
			distDest:        proptools.StringPtr("recovery_util/recovery.zip"),
			phony:           "pack-recovery-image-archive-zip",
		}, &generatedModules)

		// Insecure Recovery Image (depends on Recovery Image)
		if partitionVars.BoardAvbDebugKeyPath != "" {
			// 6. Pack Insecure Recovery Image
			packInsecureRecoveryImageName := generatedModuleName(ctx.Config(), "desktop_insecure_recovery_image")
			ctx.CreateModule(
				filesystem.DesktopInsecureRecoveryImageFactory,
				&struct{ Name *string }{Name: proptools.StringPtr(packInsecureRecoveryImageName)},
				&filesystem.DesktopInsecureRecoveryImageProperties{
					Base_recovery_image: proptools.StringPtr(":" + packRecoveryImageName),
					Partitions:          desktopPartitions,
					Debug_key:           proptools.StringPtr(partitionVars.BoardAvbDebugKeyPath),
					Algorithm:           proptools.StringPtr("SHA256_RSA4096"),
					Out:                 proptools.StringPtr("android-desktop_insecure_recovery_image.bin"),
				},
				visibilityProps,
			)
			generatedModules = append(generatedModules, filesystem.DesktopImageProperties{
				Module: proptools.StringPtr(packInsecureRecoveryImageName),
				Phony:  proptools.StringPtr("pack-insecure-recovery-image"),
				Dest:   proptools.StringPtr("android-desktop_insecure_recovery_image.bin"),
			})

			// 7. Pack Insecure Recovery Image Archive (zstd)
			createDesktopGenrule(ctx, desktopGenruleParams{
				name:            generatedModuleName(ctx.Config(), "desktop_insecure_recovery_image_archive"),
				deviceFirstSrcs: []string{":" + packInsecureRecoveryImageName},
				tools:           []string{"zstd"},
				out:             "android-desktop_insecure_recovery_image.bin.zst",
				cmd:             "$(location zstd) -T0 -cfk $(in) > $(out)",
				distTargets:     []string{"dist_files"},
				phony:           "pack-insecure-recovery-image-archive",
			}, &generatedModules)
		}
	}

	// Desktop Migration Image Generation
	if partitionVars.AndroidDesktopMigrationImage {
		// 8. Pack Migration Image
		packMigrationImageName := generatedModuleName(ctx.Config(), "desktop_migration_image")
		ctx.CreateModule(
			filesystem.DesktopImageFactory,
			&struct{ Name *string }{Name: proptools.StringPtr(packMigrationImageName)},
			&filesystem.DesktopImageModuleProperties{
				Type:       proptools.StringPtr("migration"),
				Partitions: desktopPartitions,
				Out:        proptools.StringPtr("android-desktop_migration_image.bin"),
			},
			visibilityProps,
		)
		generatedModules = append(generatedModules, filesystem.DesktopImageProperties{
			Module: proptools.StringPtr(packMigrationImageName),
			Phony:  proptools.StringPtr("pack-migration-image"),
			Dest:   proptools.StringPtr("android-desktop_migration_image.bin"),
		})

		// 9. Pack Migration Image Archive (zstd)
		createDesktopGenrule(ctx, desktopGenruleParams{
			name:            generatedModuleName(ctx.Config(), "desktop_migration_image_archive"),
			deviceFirstSrcs: []string{":" + packMigrationImageName},
			tools:           []string{"zstd"},
			out:             "android-desktop_migration_image.bin.zst",
			cmd:             "$(location zstd) -T0 -19 -cfk $(in) > $(out)",
			distTargets:     []string{"dist_files"},
			phony:           "pack-migration-image-archive",
		}, &generatedModules)
	}

	// 10. Firmware Image for dist_files. Used by the lab for provisioning.
	if firmwareModule != "" {
		createDesktopGenrule(ctx, desktopGenruleParams{
			name:            generatedModuleName(ctx.Config(), "desktop_firmware_image"),
			deviceFirstSrcs: []string{":" + firmwareModule},
			out:             ctx.Config().DeviceName() + "-firmware.img",
			cmd:             "cp $(in) $(out)",
			distTargets:     []string{"dist_files"},
			phony:           "desktop-firmware-image",
		}, &generatedModules)
	}

	return generatedModules
}
