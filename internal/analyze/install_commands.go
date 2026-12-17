package analyze

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/mod/module"
)

var pythonInstallExecutable = regexp.MustCompile(`^(?:python|pip)(?:[0-9]+(?:\.[0-9]+)*)?$`)
var debInstallPackage = regexp.MustCompile(`^([a-z0-9][a-z0-9+.-]*(?::[a-z0-9][a-z0-9-]*)?)(=[A-Za-z0-9.+:~_*-]+)?$`)
var apkInstallPackage = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9+_.-]*)(?:@[A-Za-z0-9][A-Za-z0-9_.-]*)?((?:=|~=|>=|<=|>|<|~)[A-Za-z0-9.+:_-]+)?$`)

// A package-shaped word with a fixed prefix cannot itself be an option.
// Skip the unresolved operand without assigning it a package name.
var systemPackagePattern = regexp.MustCompile(`^"?[a-zA-Z0-9][a-zA-Z0-9+.:_=-]*(?:(?:\*|\$[a-zA-Z_]\w*|\$\{[a-zA-Z_]\w*(?:/[.]/-)?\})[a-zA-Z0-9+.:_=-]*)+"?$`)

// A file glob with a path prefix expands to paths, never to option names.
var localArchiveGlob = regexp.MustCompile(`^\.?/(?:[\w.+-]+/)*[\w.+-]*\*\.(?:deb|apk)$`)
var debArchitecturePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]*:"\$[a-zA-Z_]\w*"$`)
var apkArchOption = regexp.MustCompile(`^--arch=\$\{[a-zA-Z_]\w*\}$`)

var conditionalVersionOperand = regexp.MustCompile(`^"?[a-z0-9][a-z0-9+.-]*\$\{\w+:\+~?=\$(?:\w+|\{\w+\})\}"?$`)

var bareShellVariable = regexp.MustCompile(`^\$(?:[a-zA-Z_][a-zA-Z0-9_]*|\{[a-zA-Z_][a-zA-Z0-9_]*\})$`)

var debVersionGlob = regexp.MustCompile(`^[0-9][a-zA-Z0-9.+:~_-]*\*(?:-[0-9][a-zA-Z0-9.+:~_-]*)?$`)
var debVersionExpression = regexp.MustCompile(`^[a-zA-Z0-9.+:~_-]*(?:\$(?:[a-zA-Z_]\w*|\{[a-zA-Z_]\w*\})[a-zA-Z0-9.+:~_-]*)+\*?$`)

// Keep a fixed package name when the version is a variable or a glob.
// Never interpret the expansion as a package name or a resolved version.
func debUnresolvedPin(raw string) string {
	unquote := func(s string) string {
		if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
			return s[1 : len(s)-1]
		}
		return s
	}
	name, version, ok := strings.Cut(unquote(raw), "=")
	if !ok || !debInstallPackage.MatchString(name) || (!debVersionExpression.MatchString(unquote(version)) && !debVersionGlob.MatchString(version)) {
		return ""
	}
	return name + "=" + unquote(version)
}

type commandOptions struct {
	flags, valued []string
}

func (spec commandOptions) consumed(value string) int {
	if strings.HasPrefix(value, "--") {
		option, _, attached := strings.Cut(value, "=")
		switch {
		case slices.Contains(spec.valued, option):
			if !attached {
				return 2
			}
			return 1
		case !attached && slices.Contains(spec.flags, option):
			return 1
		}
		return 0
	}
	if len(value) < 2 {
		return 0
	}
	for i := 1; i < len(value); i++ {
		option := "-" + value[i:i+1]
		if slices.Contains(spec.valued, option) {
			if i+1 == len(value) {
				return 2
			}
			return 1
		}
		if !slices.Contains(spec.flags, option) {
			return 0
		}
	}
	return 1
}

var installOptions = map[string]commandOptions{
	"deb": {
		flags: strings.Fields(`-y -V -U --force-yes --yes --assume-yes -q --quiet --no-install-recommends --install-recommends --no-install-suggests
			--allow-downgrades --allow-remove-essential --allow-change-held-packages --allow-unauthenticated --reinstall
			--download-only -d --fix-broken -f --no-remove --only-upgrade --no-upgrade
			--ignore-missing --fix-missing --update --show-progress --mark-auto --auto-remove --upgrade`),
		valued: strings.Fields(`-o --option -c --config-file -t --target-release --snapshot`),
	},
	"apk": {
		flags: strings.Fields(`--no-cache --update-cache -U --upgrade -u --latest -l --quiet -q --verbose -v
			-f --force --progress --allow-untrusted --no-interactive --no-progress --initdb --no-scripts --simulate -s --update`),
		valued: strings.Fields(`--virtual -t --repository -X --root -p --arch --keys-dir --repositories-file --cache-dir`),
	},
	"pypi": {
		flags: strings.Fields(`--upgrade -U --no-cache-dir --break-system-packages --no-index --no-deps --user --pre
			--force-reinstall --ignore-installed -I --quiet -q --verbose -v
			--disable-pip-version-check --no-build-isolation --prefer-binary --require-hashes
			--isolated --no-cache --no-compile --no-warn-script-location`),
		valued: strings.Fields(`-r --requirement -c --constraint -e --editable -f --find-links -i --index-url
			--extra-index-url --trusted-host --target -t --prefix --root --proxy --timeout --retries
			--cert --client-cert --cache-dir --log --global-option --install-option --config-settings
			-C --only-binary --no-binary --upgrade-strategy --root-user-action --progress-bar
			--platform --python-version --implementation --abi --report --python`),
	},
}

// A leading test can set a variable to either an empty string or a
// no-argument apt flag. Limit the binding to the next install, allowing
// only an intervening apt update. Never evaluate the substitution.
var conditionalAptFlag = regexp.MustCompile(
	`^\s*([a-zA-Z_]\w*)=\$\(\s*\[\s+"\$(?:\w+|\{\w+\})"\s+!?=\s+(?:"[-.\w]+"|[-.\w]+)\s+\]` +
		`\s*(?:\|\||&&)\s+echo\s+(?:"(?:-[qVy]+|--quiet|--yes)"|-[qVy]+|--quiet|--yes)\s*\)\s*&&\s*` +
		`(?:apt(?:-get)?\s+update(?:\s+\$(?:\w+|\{\w+\}))?\s*&&\s*)?`)

func aptFlagBinding(script string) (int, string) {
	match := conditionalAptFlag.FindStringSubmatch(script)
	if match == nil {
		return -1, ""
	}
	return len(match[0]), match[1]
}

var dockerEnvAssignment = regexp.MustCompile(`^[a-zA-Z_]\w*=`)

// Only unwrap literal commands. Options and expansions can change which
// word is the executable, so leave those forms to the normal rejection path.
func dockerInstallerWords(words []shellWord) []shellWord {
	for len(words) > 0 && words[0].literal {
		switch words[0].value {
		case "xargs":
			// With no xargs options, input is appended after the fixed arguments.
			if len(words) < 3 || !words[1].literal || (words[1].value != "apt" && words[1].value != "apt-get") {
				return words
			}
			return words[1:]
		case "eatmydata", "chronic":
			words = words[1:]
		case "sudo", "env":
			sudo := words[0].value == "sudo"
			words = words[1:]
			if sudo && len(words) > 0 && words[0].literal && words[0].value == "-E" {
				words = words[1:]
			}
			for len(words) > 0 && words[0].literal && dockerEnvAssignment.MatchString(words[0].value) {
				words = words[1:]
			}
		default:
			return words
		}
	}
	return nil
}

func installCommandDependencies(words []shellWord, group string, commands commandSet) []DependencyReference {
	if commands&commandSystemPackages != 0 {
		words = dockerInstallerWords(words)
	}
	if len(words) == 0 || !words[0].literal {
		return nil
	}
	executable := words[0].value
	if strings.Contains(executable, "/") && !strings.HasPrefix(executable, "/") {
		return nil
	}
	executable = path.Base(executable)
	packageType, verb := "", "install"
	switch {
	case commands&commandSystemPackages != 0 && (executable == "apt" || executable == "apt-get"):
		packageType = "deb"
	case commands&commandSystemPackages != 0 && executable == "apk":
		packageType = "apk"
		verb = "add"
	case commands&commandPip != 0 && pythonInstallExecutable.MatchString(executable):
		packageType = "pypi"
		if strings.HasPrefix(executable, "python") {
			if len(words) < 4 || !words[1].literal || words[1].value != "-m" || !words[2].literal || words[2].value != "pip" {
				return nil
			}
			words = words[2:]
		}
	default:
		return nil
	}
	installed := false
	options := true
	var dependencies []DependencyReference
	for i := 1; i < len(words); i++ {
		word := words[i]
		if (word.optionalAptFlag && installed && packageType == "deb") || (word.apkArch && options && packageType == "apk") {
			continue
		}
		if !word.literal && installed && packageType == "deb" && word.debPin != "" {
			word.value, _, _ = strings.Cut(word.debPin, "=")
		} else if !word.literal && installed && word.packagePattern && (packageType == "deb" || packageType == "apk") {
			continue
		} else if !word.literal {
			if !options {
				continue
			}
			// A bare variable may end with a flag that takes one argument.
			// Skip that possible value only if it cannot itself be a flag.
			// Only resume after a quoted expansion inside an established APT
			// operand list. Leading quoted arguments may configure the command.
			embedded := word.quotedVariable && packageType == "deb" && len(dependencies) > 0
			if !(word.bareVariable || embedded) || !installed || packageType == "pypi" || i+2 >= len(words) {
				return dependencies
			}
			next := words[i+1]
			if packageType == "deb" && (next.packagePattern || next.debPin != "") {
				// A known package expansion can occupy the option value slot.
				i++
				continue
			}
			if !next.literal || strings.HasPrefix(next.value, "-") {
				return dependencies
			}
			if _, ok := installPackage(packageType, next.value); !ok {
				return dependencies
			}
			i++
			continue
		}
		value := word.value
		if options && value == "--" {
			options = false
			continue
		}
		if options && strings.HasPrefix(value, "-") {
			if packageType == "deb" && (value == "--quiet=1" || value == "--quiet=2") {
				continue
			}
			n := installOptions[packageType].consumed(value)
			if n == 0 || i+n > len(words) || (n == 2 && packageType == "deb" && !words[i+1].literal) {
				return dependencies
			}
			i += n - 1
			continue
		}
		if !installed {
			if value != verb {
				return nil
			}
			installed = true
			continue
		}
		dep, ok := installPackage(packageType, value)
		if ok {
			if !word.literal {
				dep.Raw = word.debPin
			}
			dep.SourceGroup = group
			dep.Relationship = RelationshipDirect
			dep.Scope = ScopeBuild
			dependencies = append(dependencies, dep)
		}
	}
	return dependencies
}

func installPackage(packageType, raw string) (DependencyReference, bool) {
	if packageType == "pypi" {
		if strings.ContainsAny(raw, "$`\\") {
			return DependencyReference{}, false
		}
		lower := strings.ToLower(raw)
		for _, suffix := range []string{".zip", ".whl", ".tar.bz2", ".tbz", ".tar.gz", ".tgz", ".tar", ".tar.xz", ".txz", ".tlz", ".tar.lz", ".tar.lzma"} {
			if strings.HasSuffix(lower, suffix) {
				return DependencyReference{}, false
			}
		}
		dep, err := parsePythonRequirement(raw)
		return dep, err == nil
	}
	pattern := debInstallPackage
	if packageType == "apk" {
		pattern = apkInstallPackage
	}
	match := pattern.FindStringSubmatch(raw)
	if match == nil {
		return DependencyReference{}, false
	}
	return DependencyReference{PackageType: PackageType(packageType), Raw: raw, Name: match[1], VersionConstraint: match[2], OriginKind: OriginRegistry}, true
}

func goInstallPackages(words []shellWord, group string) []DependencyReference {
	if len(words) < 3 || !words[0].literal || words[0].value != "go" || !words[1].literal || words[1].value != "install" {
		return nil
	}
	var deps []DependencyReference
	for i := 2; i < len(words); i++ {
		word := words[i]
		if !word.literal {
			break
		}
		if flag, _, attached := strings.Cut(word.value, "="); strings.HasPrefix(flag, "-") {
			switch flag {
			case "-v", "-x", "-race", "-trimpath", "--":
			case "-tags", "-ldflags", "-gcflags", "-mod", "-modfile", "-buildmode":
				if !attached {
					i++
				}
			default:
				return deps
			}
			continue
		}
		name, version, pinned := strings.Cut(word.value, "@")
		host, _, _ := strings.Cut(name, "/")
		if !strings.Contains(host, ".") || strings.Contains(name, "...") || module.CheckImportPath(name) != nil {
			continue
		}
		if pinned && (version == "" || module.CheckFilePath(version) != nil || strings.ContainsAny(version, "/$@ ")) {
			continue
		}
		deps = append(deps, DependencyReference{PackageType: "golang", Raw: word.value, Name: name, VersionConstraint: version,
			SourceGroup: group, Scope: ScopeBuild, Relationship: RelationshipDirect})
	}
	return deps
}
