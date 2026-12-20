package analyze

import (
	"regexp"
	"strings"

	"github.com/distribution/reference"
)

type mavenBootImage struct {
	Builder    string   `xml:"builder"`
	RunImage   string   `xml:"runImage"`
	Buildpacks []string `xml:"buildpacks>buildpack"`
}

var bootBuilderBuildpackID = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*/[a-z0-9][a-z0-9._-]*@[0-9A-Za-z][0-9A-Za-z._+-]*$`)

func appendMavenBootImage(deps []DependencyReference, incomplete []string, image mavenBootImage, group string, relationship Relationship, plugin string, properties mavenInterpolationProperties) ([]DependencyReference, []string) {
	add := func(field, raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		value, resolved := resolveMavenValue(raw, properties)
		source := group + ".image." + field
		if resolved && field == "buildpacks" && (strings.HasPrefix(value, "urn:cnb:builder:") || bootBuilderBuildpackID.MatchString(value)) {
			// This selects a buildpack already bundled in the builder.
			return
		}
		dep, ok := mavenBootInput(value, field == "buildpacks")
		if !resolved || !ok {
			incomplete = append(incomplete, source+" contains an unsupported or unresolved build input")
			return
		}
		dep.Raw = raw
		dep.SourceGroup = source
		dep.Relationship = relationship
		dep.Scope = ScopeBuild
		if dep.Attributes == nil {
			dep.Attributes = map[string]string{}
		}
		dep.Attributes["maven_plugin"] = plugin
		deps = append(deps, dep)
	}
	add("builder", image.Builder)
	add("runImage", image.RunImage)
	for _, pack := range image.Buildpacks {
		add("buildpacks", pack)
	}
	return deps, incomplete
}

func mavenBootInput(value string, buildpack bool) (DependencyReference, bool) {
	image, explicit := strings.CutPrefix(value, "docker://")
	if explicit {
		image = strings.TrimPrefix(image, "/")
	}
	parsed, err := reference.Parse(image)
	if err != nil {
		return DependencyReference{}, false
	}
	if buildpack && !explicit {
		// Bare buildpack IDs and local paths can also parse as image names.
		// Only a tag or digest makes an implicit image reference unambiguous.
		_, tagged := parsed.(reference.Tagged)
		_, digested := parsed.(reference.Digested)
		if !tagged && !digested {
			return DependencyReference{}, false
		}
	}
	return dockerImageDependency(image)
}
