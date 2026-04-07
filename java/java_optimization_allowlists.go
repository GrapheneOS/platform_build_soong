package java

var (
	// DO NOT ADD TO THIS LIST! It is only introduced as a temporary solution to
	// ease optimization enforcement for the entire platform.
	// TODO(b/432031691): Remove this exemption list after upgrading all targets
	// to use full optimization.
	aospLegacyOptimizationRequirementExemptionAllowlist = map[string]bool{
		"CredentialManager":  true,
		"Launcher3QuickStep": true,
		"ThemePicker":        true,
	}

	// Union of aosp and internal allowlists
	LegacyOptimizationRequirementExemptionAllowlist = map[string]bool{}
)

func init() {
	for k, v := range aospLegacyOptimizationRequirementExemptionAllowlist {
		LegacyOptimizationRequirementExemptionAllowlist[k] = v
	}
}
