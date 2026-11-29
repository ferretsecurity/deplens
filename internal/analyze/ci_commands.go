package analyze

import (
	"fmt"
	"strings"
)

func ciCommandPackages(value any, group string, commands commandSet) commandPackages {
	var packages commandPackages
	switch script := value.(type) {
	case []any:
		for i, entry := range script {
			found := ciCommandPackages(entry, fmt.Sprintf("%s[%d]", group, i), commands)
			packages.npm = append(packages.npm, found.npm...)
			packages.installs = append(packages.installs, found.installs...)
			packages.warnings = append(packages.warnings, found.warnings...)
		}
	case string:
		if !npmCommandPattern.MatchString(script) {
			commands &^= commandNPM
		}
		if !strings.Contains(script, "pip") && !strings.Contains(script, "install") {
			commands &^= commandPip | commandGo
		}
		if commands == 0 {
			return packages
		}
		found, err := commands.shellPackages(script, group)
		if err == nil {
			return found
		}
		if commands&commandNPM != 0 {
			packages.warnings = []string{fmt.Sprintf("%s: npm command shell could not be parsed: %v", group, err)}
		}
	}
	return packages
}
