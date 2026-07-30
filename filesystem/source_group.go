package filesystem

import (
	"strings"

	"android/soong/android"
	"github.com/google/blueprint"
)

//go:generate go run ../../blueprint/gobtools/codegen

func init() {
	registerSourceGroupComponents(android.InitRegistrationContext)
}

func registerSourceGroupComponents(ctx android.RegistrationContext) {
	ctx.RegisterModuleType("source_group", sourceGroupFactory)
	ctx.RegisterModuleType("source_group_defaults", sourceGroupDefaultsFactory)
}

// @auto-generate: gob
type sourceGroupInfo struct {
	groupName string
	projects  []string
}

var sourceGroupInfoProvider = blueprint.NewProvider[sourceGroupInfo]()

type sourceGroupProperties struct {
	// Group_name specifies an optional override name for the source group.
	// If omitted, the module name (`name`) is used as the group name.
	// This is the name of the tag to checkout partially from the full tree.
	// For example, it is the name of groups in repo manifest.
	Group_name *string

	// Projects lists the relative source paths included in this source group.
	// The paths must be the roots of repositories that can be checked out individually.
	Projects []string
}

type sourceGroupModule struct {
	android.ModuleBase
	android.DefaultableModuleBase
	properties sourceGroupProperties
}

func (p *sourceGroupModule) GenerateAndroidBuildActions(ctx android.ModuleContext) {
	groupName := p.Name()
	if p.properties.Group_name != nil && *p.properties.Group_name != "" {
		groupName = *p.properties.Group_name
	}

	android.SetProvider(ctx, sourceGroupInfoProvider, sourceGroupInfo{
		groupName: groupName,
		projects:  p.properties.Projects,
	})
}

func sourceGroupFactory() android.Module {
	module := &sourceGroupModule{}
	module.AddProperties(&module.properties)
	android.InitAndroidModule(module)
	android.InitDefaultableModule(module)
	return module
}

type sourceGroupDefaultsModule struct {
	android.ModuleBase
	android.DefaultsModuleBase
}

func sourceGroupDefaultsFactory() android.Module {
	module := &sourceGroupDefaultsModule{}
	module.AddProperties(&sourceGroupProperties{})
	android.InitDefaultsModule(module)
	return module
}

// getProjectPath returns the matching Git project path for the given moduleDir.
// Since repository roots in manifest files are disjoint subdirectories,
// matching terminates immediately upon the first prefix match.
func getProjectPath(moduleDir string, allowedProjects map[string]bool) string {
	for projPath := range allowedProjects {
		if strings.HasPrefix(moduleDir, projPath) {
			if len(moduleDir) == len(projPath) || moduleDir[len(projPath)] == '/' {
				return projPath
			}
		}
	}
	return ""
}

// verifyImageBoundary checks if all packaging specs belong to the allowed group.
func verifyImageBoundary(ctx android.ModuleContext, specs map[string]android.PackagingSpec, info sourceGroupInfo) {
	allowedProjects := make(map[string]bool)
	for _, proj := range info.projects {
		allowedProjects[proj] = true
	}

	for _, specRel := range android.SortedKeys(specs) {
		spec := specs[specRel]
		if spec.SkipInstall() {
			continue
		}

		ownerDir := spec.OwnerDir()
		if ownerDir == "" {
			continue
		}

		projPath := getProjectPath(ownerDir, allowedProjects)
		if projPath == "" || !allowedProjects[projPath] {
			ctx.ModuleErrorf("Module %q in project %q is installed in system partition but not in source_group %q", spec.Owner(), ownerDir, info.groupName)
		}
	}
}
