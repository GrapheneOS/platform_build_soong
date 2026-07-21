package filesystem

import (
	"android/soong/android"

	"github.com/google/blueprint/proptools"
)

// Note: pctx is declared in build/soong/filesystem/filesystem.go

type DesktopPartitionsProperties struct {
	Boot         *string `android:"path"`
	Vendor_boot  *string `android:"path"`
	Vbmeta       *string `android:"path"`
	Super        *string `android:"path"`
	Init_boot    *string `android:"path"`
	Pvmfw        *string `android:"path"`
	Dtbo         *string `android:"path"`
	Esp          *string `android:"path"`
	Ota_recovery *string `android:"path"`
}

func (p *DesktopPartitionsProperties) AddFlagsToCommand(ctx android.ModuleContext, cmd *android.RuleBuilderCommand) {
	addFlag := func(flag string, srcPtr *string) {
		if srcPtr != nil && *srcPtr != "" {
			cmd.FlagWithInput(flag, android.PathForModuleSrc(ctx, *srcPtr))
		}
	}
	addFlag("--super_image ", p.Super)
	addFlag("--boot_image ", p.Boot)
	addFlag("--init_boot_image ", p.Init_boot)
	addFlag("--vendor_boot_image ", p.Vendor_boot)
	addFlag("--vbmeta_image ", p.Vbmeta)
	addFlag("--pvmfw_image ", p.Pvmfw)
	addFlag("--dtbo-image ", p.Dtbo)
	addFlag("--esp_image ", p.Esp)
	addFlag("--ota_recovery_image ", p.Ota_recovery)
}

type DesktopImageModuleProperties struct {
	Type       *string
	Partitions DesktopPartitionsProperties
	Out        *string
}

type desktopImage struct {
	android.ModuleBase
	properties DesktopImageModuleProperties
}

func DesktopImageFactory() android.Module {
	module := &desktopImage{}
	android.InitAndroidArchModule(module, android.DeviceSupported, android.MultilibFirst)
	module.AddProperties(&module.properties)
	return module
}

func (p *desktopImage) DepsMutator(ctx android.BottomUpMutatorContext) {
	ctx.AddHostToolDependencies("sbox")
	if proptools.String(p.properties.Type) == "main" {
		ctx.AddHostToolDependencies("pack_image")
	} else if proptools.String(p.properties.Type) == "migration" {
		ctx.AddHostToolDependencies("pack_migration_image")
	}
}

func (p *desktopImage) GenerateAndroidBuildActions(ctx android.ModuleContext) {
	if p.properties.Type == nil ||
		(*p.properties.Type != "main" && *p.properties.Type != "migration") ||
		p.properties.Out == nil ||
		*p.properties.Out == "" {
		ctx.PropertyErrorf("type/out", "invalid properties")
		return
	}
	sboxOutDir := android.PathForModuleOut(ctx, "sbox")
	manifestPath := android.PathForModuleOut(ctx, "desktop_image.sbox.textproto")
	builder := android.NewRuleBuilder(pctx, ctx).Sbox(sboxOutDir, manifestPath)

	cmd := builder.Command()
	if *p.properties.Type == "main" {
		cmd.BuiltTool("pack_image")
	} else {
		cmd.BuiltTool("pack_migration_image")
	}
	cmd.Flag("--noarchive")

	p.properties.Partitions.AddFlagsToCommand(ctx, cmd)

	outPath := sboxOutDir.Join(ctx, proptools.String(p.properties.Out))
	cmd.Flag("--out_dir").OutputDir().ImplicitOutput(outPath)

	builder.Build("desktop_image", "Build desktop image")
	ctx.SetOutputFiles(android.Paths{outPath}, "")
}
