package analyze

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/distribution/reference"
	"go.yaml.in/yaml/v4"
)

type githubSetupInput struct{ field, name string }

var githubSetupInputs = map[string][]githubSetupInput{
	"abatilo/actions-poetry":                 {{"poetry-version", "poetry"}},
	"actions-rust-lang/setup-rust-toolchain": {{"toolchain", "rust"}},
	"actions/setup-dotnet":                   {{"dotnet-version", "dotnet"}},
	"actions/setup-go":                       {{"go-version", "go"}},
	"actions/setup-java":                     {{"java-version", "java"}},
	"actions/setup-node":                     {{"node-version", "node"}},
	"actions/setup-python":                   {{"python-version", "python"}},
	"aquasecurity/setup-trivy":               {{"version", "trivy"}},
	"aquasecurity/trivy-action":              {{"version", "trivy"}},
	"astral-sh/ruff-action":                  {{"version", "ruff"}},
	"astral-sh/setup-uv":                     {{"version", "uv"}},
	"azure/setup-helm":                       {{"version", "helm"}},
	"azure/setup-kubectl":                    {{"version", "kubectl"}},
	"biomejs/setup-biome":                    {{"version", "biome"}},
	"bufbuild/buf-setup-action":              {{"version", "buf"}},
	"chia-network/actions/setup-python":      {{"python-version", "python"}},
	"cloudflare/wrangler-action":             {{"wranglerVersion", "wrangler"}},
	"conda-incubator/setup-miniconda":        {{"miniforge-version", "miniforge"}, {"python-version", "python"}},
	"crystal-lang/install-crystal":           {{"crystal", "crystal"}},
	"cycjimmy/semantic-release-action":       {{"semantic_version", "semantic-release"}},
	"dart-lang/setup-dart":                   {{"sdk", "dart"}},
	"denoland/setup-deno":                    {{"deno-version", "deno"}},
	"docker/setup-buildx-action":             {{"version", "buildx"}},
	"docker/setup-compose-action":            {{"version", "docker-compose"}},
	"docker/setup-docker-action":             {{"version", "docker"}},
	"dtolnay/rust-toolchain":                 {{"toolchain", "rust"}},
	"erlef/setup-beam": {
		{"elixir-version", "elixir"},
		{"gleam-version", "gleam"},
		{"otp-version", "erlang"},
		{"rebar3-version", "rebar3"},
	},
	"expo/expo-github-action":        {{"eas-version", "eas-cli"}},
	"extractions/setup-just":         {{"just-version", "just"}},
	"fast-actions/setup-dotnet":      {{"sdk-version", "dotnet"}},
	"foundry-rs/foundry-toolchain":   {{"version", "foundry"}},
	"github/gh-aw-actions/setup-cli": {{"version", "gh-aw"}},
	"golangci/golangci-lint-action":  {{"version", "golangci-lint"}},
	"goreleaser/goreleaser-action":   {{"version", "goreleaser"}},
	"graalvm/setup-graalvm":          {{"java-version", "java"}, {"version", "graalvm"}},
	"gradle/actions/setup-gradle":    {{"gradle-version", "gradle"}},
	"hashicorp/setup-packer":         {{"version", "packer"}},
	"hashicorp/setup-terraform":      {{"terraform_version", "terraform"}},
	"helm/chart-releaser-action":     {{"version", "chart-releaser"}},
	"helm/chart-testing-action":      {{"version", "chart-testing"}},
	"helm/kind-action": {
		{"kubectl_version", "kubectl"},
		{"version", "kind"},
	},
	"j178/prek-action":                     {{"prek-version", "prek"}},
	"jakebailey/pyright-action":            {{"version", "pyright"}},
	"jdx/mise-action":                      {{"version", "mise"}},
	"julia-actions/setup-julia":            {{"version", "julia"}},
	"jwlawson/actions-setup-cmake":         {{"cmake-version", "cmake"}},
	"moonrepo/setup-rust":                  {{"channel", "rust"}},
	"mozilla-actions/sccache-action":       {{"version", "sccache"}},
	"opentofu/setup-opentofu":              {{"tofu_version", "tofu"}},
	"oracle-actions/setup-java":            {{"release", "java"}},
	"oven-sh/setup-bun":                    {{"bun-version", "bun"}},
	"pdm-project/setup-pdm":                {{"version", "pdm"}},
	"peaceiris/actions-hugo":               {{"hugo-version", "hugo"}},
	"pnpm/action-setup":                    {{"version", "pnpm"}},
	"pnpm/setup":                           {{"version", "pnpm"}, {"runtime", "node"}},
	"prefix-dev/setup-pixi":                {{"pixi-version", "pixi"}},
	"pulumi/actions":                       {{"pulumi-version", "pulumi"}},
	"pyo3/maturin-action":                  {{"maturin-version", "maturin"}},
	"raven-actions/actionlint":             {{"version", "actionlint"}},
	"reviewdog/action-setup":               {{"reviewdog_version", "reviewdog"}},
	"ruby/setup-ruby":                      {{"ruby-version", "ruby"}},
	"sigstore/cosign-installer":            {{"cosign-release", "cosign"}},
	"snok/install-poetry":                  {{"version", "poetry"}},
	"stcarolas/setup-maven":                {{"maven-version", "maven"}},
	"subosito/flutter-action":              {{"flutter-version", "flutter"}},
	"supabase/setup-cli":                   {{"version", "supabase"}},
	"superfly/flyctl-actions/setup-flyctl": {{"version", "flyctl"}},
	"swift-actions/setup-swift":            {{"swift-version", "swift"}},

	"tempoxyz/gh-actions/vendor/pnpm/action-setup": {{"version", "pnpm"}},

	"terraform-linters/setup-tflint": {{"tflint_version", "tflint"}},
	"voidzero-dev/setup-vp":          {{"node-version", "node"}, {"version", "vite-plus"}},
	"zizmorcore/zizmor-action":       {{"version", "zizmor"}},
}

var githubToolWildcard = regexp.MustCompile(`^[vV]?[0-9]+(?:\.[0-9]+)?\.[xX*]$`)

// Keep numeric comparisons as declared, without resolving the selected release.
const githubToolComparison = `(?:~>|[<>]=?|[=~^])[ \t]*[vV]?[0-9]+(?:\.[0-9]+){0,2}`

var githubToolRange = regexp.MustCompile(`^` + githubToolComparison + `(?:(?:[ \t]+|[ \t]*\|\|[ \t]*)` + githubToolComparison + `)*$`)

var githubNodeLTS = regexp.MustCompile(`^lts/(?:[A-Za-z]+|\*)$`)

var githubZizmorRC = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+rc[0-9]+$`)

const githubPythonVersion = `[0-9]+(?:\.[0-9]+){0,2}`

var githubPythonRange = regexp.MustCompile(`^(?:==[ \t]*` + githubPythonVersion + `|` + githubPythonVersion + `[ \t]+-[ \t]+` + githubPythonVersion + `)$`)
var githubPythonSelector = regexp.MustCompile(`^(3\.[0-9]+(\.[0-9]+)?t|pypy-3\.[0-9]+(-nightly)?)$`)
var githubDotnetMajor = regexp.MustCompile(`^[0-9]+\.x\.x$`)
var githubDotnetBand = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]xx$`)
var githubGraalVMInnovation = regexp.MustCompile(`^[1-9][0-9]*i-latest$`)
var githubJRuby = regexp.MustCompile(`^jruby-[0-9]+(\.[0-9]+){1,3}$`)
var githubNodeAlternatives = regexp.MustCompile(`^[0-9]+([ \t]*\|\|[ \t]*[0-9]+)+$`)

func githubSetupChannel(tool, value string) bool {
	switch tool {
	case "zizmor":
		return value == "latest" || githubZizmorRC.MatchString(value)
	case "node":
		return value == "*" || githubNodeAlternatives.MatchString(value) || value == "latest" || value == "current" || value == "node" || githubNodeLTS.MatchString(value)
	case "go":
		return value == "stable" || value == "oldstable" || (strings.HasPrefix(value, "^") && githubToolWildcard.MatchString(value[1:]))
	case "python":
		return value == "*" || githubPythonSelector.MatchString(value) || githubPythonRange.MatchString(value)
	case "ruby":
		return value == "ruby" || value == "head" || value == "mswin" || githubJRuby.MatchString(value)
	case "dotnet":
		return value == "latest" || githubDotnetBand.MatchString(value)
	case "dart":
		return value == "latest" || value == "stable"
	case "pulumi":
		return value == "latest" || value == "dev"
	case "goreleaser":
		return value == "latest" || value == "nightly"
	case "deno":
		return value == "vx.x.x" || value == "latest" || value == "canary"
	case "bun":
		return value == "latest" || value == "canary"
	case "uv":
		return value == "latest" || value == "latest-known"
	case "golangci-lint":
		return value == "latest" || githubFullSHA.MatchString(value)
	case "graalvm":
		return value == "mandrel-latest" || githubGraalVMInnovation.MatchString(value)
	case "foundry":
		return value == "nightly"
	case "java":
		return value == "EA" || value == "latest-ea"
	case "julia":
		return value == "lts"
	case "prek":
		return value == "latest-known"
	case "biome", "elixir", "tflint", "buildx", "docker", "docker-compose", "eas-cli",
		"miniforge", "packer", "pixi", "reviewdog", "supabase",
		"helm", "hugo", "kubectl", "pnpm", "poetry", "renovate", "ruff":
		return value == "latest"
	case "rust":
		return githubRustChannel(value) || githubRustTarget.MatchString(value)
	default:
		return false
	}
}

func githubRustChannel(value string) bool {
	channel, date, dated := strings.Cut(value, "-")
	switch channel {
	case "stable", "beta", "nightly":
		if !dated {
			return true
		}
		_, err := time.Parse(time.DateOnly, date)
		return err == nil
	default:
		return false
	}
}

// Only explicit toolchain inputs accept relative dates and target triples.
var githubRustRelative = regexp.MustCompile(`^stable (1 week|([2-9]|[1-9][0-9]+) weeks) ago$`)
var githubRustTarget = regexp.MustCompile(`^(stable|beta|nightly)-(x86_64|i686|aarch64)-(pc-windows-(gnu|msvc)|unknown-linux-(gnu|musl)|apple-darwin)$`)

var githubRustRelease = regexp.MustCompile(`^1\.[0-9]+(?:\.[0-9]+)?$`)

// dtolnay/rust-toolchain uses the action ref as the default toolchain.
func githubRustRevision(action DependencyReference, step *yaml.Node) bool {
	if !strings.EqualFold(action.Attributes["source_url"], "https://github.com/dtolnay/rust-toolchain") ||
		!(githubRustChannel(action.VersionConstraint) || githubRustRelease.MatchString(action.VersionConstraint)) {
		return false
	}
	if githubYAMLField(step, "<<") != nil {
		return false
	}
	inputs := githubYAMLField(step, "with")
	if inputs == nil {
		return true
	}
	if inputs.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i < len(inputs.Content); i += 2 {
		key := inputs.Content[i].Value
		if key == "<<" || strings.EqualFold(key, "toolchain") {
			return false
		}
	}
	return true
}

func appendGitHubSetupDependencies(deps []DependencyReference, action DependencyReference, step *yaml.Node, group string, index int) []DependencyReference {
	if action.OriginKind != OriginGit {
		return deps
	}
	name := strings.ToLower(action.Name)
	if name == "dtolnay/rust-toolchain" && githubRustRevision(action, step) {
		return append(deps, githubSetupReference("rust", action.VersionConstraint, fmt.Sprintf("%s[%d].uses", group, index)))
	}
	switch name {
	case "jaxxstorm/action-install-gh-release", "sigoden/install-binary":
		if strings.EqualFold(action.Attributes["source_url"], "https://github.com/"+name) {
			return appendGitHubRelease(deps, step, fmt.Sprintf("%s[%d].with.tag", group, index))
		}
	case "jdx/mise-action":
		inputs := githubYAMLField(step, "with")
		if githubYAMLField(inputs, "version") == nil {
			minimum := githubYAMLField(inputs, "min_version")
			if minimum != nil && minimum.Kind == yaml.ScalarNode {
				if value := strings.TrimSpace(minimum.Value); githubVersionLabel.MatchString(value) {
					return append(deps, githubSetupReference("mise", ">="+value, fmt.Sprintf("%s[%d].with.min_version", group, index)))
				}
			}
			return deps
		}
	case "actions/setup-java":
		pkg := githubYAMLField(step, "with", "java-package")
		if pkg != nil && pkg.Kind == yaml.ScalarNode && strings.TrimSpace(pkg.Value) == "jre" {
			return (githubSetupInput{"java-version", "java-jre"}).appendDependencies(deps, step, name, group, index)
		}
	case "docker/setup-docker-action":
		inputs := githubYAMLField(step, "with")
		if githubYAMLField(inputs, "version") == nil {
			if channel := githubYAMLField(inputs, "channel"); channel != nil && channel.Kind == yaml.ScalarNode {
				switch value := strings.TrimSpace(channel.Value); value {
				case "stable", "edge", "test":
					return append(deps, githubSetupReference("docker", value, fmt.Sprintf("%s[%d].with.channel", group, index)))
				}
			}
		}
	case "subosito/flutter-action":
		inputs := githubYAMLField(step, "with")
		if githubYAMLField(inputs, "flutter-version") == nil && githubYAMLField(inputs, "flutter-version-file") == nil {
			if channel := githubYAMLField(inputs, "channel"); channel != nil && channel.Kind == yaml.ScalarNode {
				switch value := strings.TrimSpace(channel.Value); value {
				case "stable", "beta", "master":
					return append(deps, githubSetupReference("flutter", value, fmt.Sprintf("%s[%d].with.channel", group, index)))
				}
			}
		}
	case "baptiste0928/cargo-install":
		return appendGitHubCargoInstall(deps, githubYAMLField(step, "with"), fmt.Sprintf("%s[%d].with.crate", group, index))
	case "helm/kind-action":
		deps = appendGitHubSetupImage(deps, step, group, index, "node_image", nil)
	case "renovatebot/github-action":
		if githubYAMLField(step, "with", "renovate-image") != nil {
			return appendGitHubSetupImage(deps, step, group, index, "renovate-image", githubYAMLField(step, "with", "renovate-version"))
		}
		return (githubSetupInput{"renovate-version", "renovate"}).appendDependencies(deps, step, name, group, index)
	}
	for _, input := range githubSetupInputs[name] {
		deps = input.appendDependencies(deps, step, name, group, index)
	}
	return deps
}

func (input githubSetupInput) appendDependencies(deps []DependencyReference, step *yaml.Node, action, group string, index int) []DependencyReference {
	node := githubYAMLField(step, "with", input.field)
	if node == nil || node.Kind != yaml.ScalarNode {
		return deps
	}
	// Read the original scalar so a Python version like 3.10 retains its last digit.
	value := strings.TrimSpace(node.Value)
	if action == "fast-actions/setup-dotnet" && !strings.Contains(value, "${{") {
		value = strings.ReplaceAll(value, ",", "\n")
	}
	if action == "docker/setup-docker-action" {
		if tag, ok := strings.CutPrefix(value, "type=image,tag="); ok {
			if !githubVersionLabel.MatchString(tag) {
				return deps
			}
			value = tag
		}
	}
	if input.field == "runtime" {
		switch value {
		case "node", "bun", "deno":
			return append(deps, githubSetupReference(value, "", fmt.Sprintf("%s[%d].with.runtime", group, index)))
		}
		selector, constraint, ok := strings.Cut(value, "@")
		if !ok || selector != input.name || strings.TrimSpace(constraint) != constraint {
			return deps
		}
		value = constraint
	}
	if strings.Contains(value, "\n") {
		switch input.name {
		case "java", "java-jre", "dotnet", "python":
		default:
			return deps
		}
	}
	inExpression := false
	for line := range strings.SplitSeq(value, "\n") {
		if inExpression || strings.Contains(line, "${{") {
			inExpression = !strings.Contains(line, "}}")
			continue
		}
		version := strings.TrimSpace(line)
		fastSDK := action == "fast-actions/setup-dotnet" && (version == "lts" || version == "sts" || githubDotnetMajor.MatchString(version))
		bareLTS := input.name == "node" && version == "lts" && (action == "pnpm/setup" || action == "voidzero-dev/setup-vp")
		relativeRust := action == "dtolnay/rust-toolchain" && githubRustRelative.MatchString(version)
		if !fastSDK && !bareLTS && !relativeRust && !githubVersionLabel.MatchString(version) && !githubToolWildcard.MatchString(version) && !githubToolRange.MatchString(version) &&
			!githubSetupChannel(input.name, version) {
			continue
		}
		deps = append(deps, githubSetupReference(input.name, version, fmt.Sprintf("%s[%d].with.%s", group, index, input.field)))
	}
	return deps
}

func githubSetupReference(name, version, group string) DependencyReference {
	raw := name
	if version != "" {
		raw += "@" + version
	}
	return DependencyReference{
		PackageType: "generic", Raw: raw, Name: name,
		VersionConstraint: version, SourceGroup: group,
		Relationship: RelationshipDirect, Scope: ScopeBuild,
	}
}

func appendGitHubSetupImage(deps []DependencyReference, step *yaml.Node, group string, index int, field string, version *yaml.Node) []DependencyReference {
	node := githubYAMLField(step, "with", field)
	if node == nil || node.Kind != yaml.ScalarNode || node.Tag == "!!null" {
		return deps
	}
	image := strings.TrimSpace(node.Value)
	parsed, err := reference.Parse(image)
	if err != nil {
		return deps
	}
	// A complete image already supplies its own tag or digest.
	named, ok := parsed.(reference.Named)
	if !ok {
		return deps
	}
	if version != nil && reference.IsNameOnly(named) {
		if version.Kind != yaml.ScalarNode || version.Tag == "!!null" {
			return deps
		}
		image += ":" + strings.TrimSpace(version.Value)
		if _, err := reference.Parse(image); err != nil {
			return deps
		}
	}
	dep, ok := dockerImageDependency(image)
	if !ok {
		return deps
	}
	dep.SourceGroup = fmt.Sprintf("%s[%d].with.%s", group, index, field)
	dep.Scope = ScopeBuild
	dep.Relationship = RelationshipDirect
	return append(deps, dep)
}

var githubCrateName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)

func appendGitHubCargoInstall(deps []DependencyReference, inputs *yaml.Node, group string) []DependencyReference {
	crate := githubYAMLField(inputs, "crate")
	if crate == nil || crate.Kind != yaml.ScalarNode || crate.Tag != "!!str" {
		return deps
	}
	name := strings.TrimSpace(crate.Value)
	if !githubCrateName.MatchString(name) {
		return deps
	}
	fields := map[string]any{}
	if git := githubYAMLField(inputs, "git"); git != nil {
		raw := strings.TrimSpace(git.Value)
		u, err := url.Parse(raw)
		if git.Kind != yaml.ScalarNode || strings.Contains(raw, "$") || err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path == "" || u.RawQuery != "" || u.Fragment != "" {
			return deps
		}
		fields["git"] = raw
	}
	if version := githubYAMLField(inputs, "version"); version != nil && version.Kind == yaml.ScalarNode {
		value := strings.TrimSpace(version.Value)
		if githubVersionLabel.MatchString(value) || githubToolWildcard.MatchString(value) || githubToolRange.MatchString(value) {
			fields["version"] = value
		}
	}
	// Unlike a registry entry in Cargo.toml, cargo install allows an omitted version.
	dep, ok, _ := cargoManifestDependency(name, fields, cargoManifestGroup{name: group, scope: ScopeBuild, relationship: RelationshipDirect})
	if ok {
		dep.PackageType = "cargo"
		deps = append(deps, dep)
	}
	return deps
}

var githubReleaseRepo = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+$`)
var githubReleaseTag = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.+-]*(/[A-Za-z0-9_][A-Za-z0-9_.+-]*)*$`)

func appendGitHubRelease(deps []DependencyReference, step *yaml.Node, group string) []DependencyReference {
	repo, tag := githubYAMLField(step, "with", "repo"), githubYAMLField(step, "with", "tag")
	if repo == nil || tag == nil || repo.Kind != yaml.ScalarNode || tag.Kind != yaml.ScalarNode || tag.Tag == "!!null" {
		return deps
	}
	name, ref := strings.TrimSpace(repo.Value), strings.TrimSpace(tag.Value)
	if !githubReleaseRepo.MatchString(name) || strings.HasSuffix(name, "/.") || strings.Contains(name, "..") || !githubReleaseTag.MatchString(ref) || strings.Contains(ref, "..") || strings.HasSuffix(ref, ".") || strings.HasSuffix(ref, ".lock") {
		return deps
	}
	dep, ok := (githubActionsWorkflowParser{}).repositoryDependency(name+"@"+ref, group)
	if !ok {
		return deps
	}
	dep.PackageType = "github"
	dep.Scope = ScopeBuild
	dep.Attributes["source_ref_kind"] = "tag"
	return append(deps, dep)
}
