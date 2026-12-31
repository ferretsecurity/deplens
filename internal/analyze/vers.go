package analyze

import (
	"regexp"
	"strings"

	"github.com/git-pkgs/vers"
)

var npmPartialRange = regexp.MustCompile(`(?:^|[\s|<>=])[vV]?\d+(?:\.\d+)?(?:\.[xX*]){0,2}(?:$|[\s|])`)
var npmPrerelease = regexp.MustCompile(`\d\.\d+\.\d+-`)

// applyDependencyVERS derives canonical VERS URIs from extracted native
// constraints. Constraints that cannot be represented are intentionally left
// without VERS so callers can continue to use the original raw constraint.
func applyDependencyVERS(dependencies []DependencyReference) {
	for idx := range dependencies {
		dependency := &dependencies[idx]
		constraint := dependency.VersionConstraint
		if dependency.PackageType == "pypi" && dependency.Relationship == RelationshipDirect {
			if strings.TrimSpace(constraint) == "*" {
				dependency.VERS = "vers:pypi/*"
				continue
			}
			if isPoetryDeclarationGroup(dependency.SourceGroup) {
				constraint, _ = parsePoetryConstraint(constraint)
			}
		}
		dependency.VERS = dependencyVERS(dependency.PackageType, constraint)
	}
}

func dependencyVERS(packageType PackageType, versionConstraint string) string {
	if strings.Contains(versionConstraint, "${") || strings.Contains(versionConstraint, "$(") {
		return ""
	}

	nativeScheme, outputScheme, ok := versSchemeForPackageType(packageType)
	if !ok || strings.Trim(versionConstraint, " \t\r\n<>=!^~|,") == "" {
		return ""
	}

	if packageType == "maven" {
		versionConstraint = strings.TrimSpace(versionConstraint)
		// Gradle and Ivy selectors are not Maven minimum-version constraints.
		if isDynamicJVMVersionSelector(versionConstraint) {
			return ""
		}
		if !strings.ContainsAny(versionConstraint, "[]()<>=!^~|,*") {
			versionConstraint = "[" + versionConstraint + "]"
		}
	}

	parsed, err := vers.ParseNative(versionConstraint, nativeScheme)
	if err != nil {
		return ""
	}
	if packageType == "npm" && npmPartialRange.MatchString(versionConstraint) {
		// Merging union branches can drop an explicit prerelease.
		if parsed.IsEmpty() || (strings.Contains(versionConstraint, "||") && npmPrerelease.MatchString(versionConstraint)) {
			return ""
		}
		// The native parser expands partial ranges in Intervals, but its raw
		// constraints can render them as exact versions or with different bounds.
		parsed.RawConstraints = nil
	}
	return vers.ToVersString(parsed, outputScheme)
}

func versSchemeForPackageType(packageType PackageType) (nativeScheme, outputScheme string, ok bool) {
	switch packageType {
	case "pypi", "golang", "npm", "maven", "gem", "cargo":
		return string(packageType), string(packageType), true
	default:
		return "", "", false
	}
}

func isDynamicJVMVersionSelector(value string) bool {
	return strings.HasPrefix(value, "latest.") || strings.HasSuffix(value, "+")
}
