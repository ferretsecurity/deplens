package analyze

import "fmt"

func ciCommandPackages(value any, group string, commands commandSet) commandPackages {
	var packages commandPackages
	switch script := value.(type) {
	case []any:
		for i, entry := range script {
			found := ciCommandPackages(entry, fmt.Sprintf("%s[%d]", group, i), commands)
			packages.dependencies = append(packages.dependencies, found.dependencies...)
			packages.warnings = append(packages.warnings, found.warnings...)
		}
	case string:
		found, err := commands.shellPackages(script, group)
		if err == nil {
			return found
		}
		if commands&commandNPM != 0 && npmCommandWarningHint.MatchString(script) {
			packages.warnings = []string{fmt.Sprintf("%s: npm command shell could not be parsed: %v", group, err)}
		}
	}
	return packages
}
