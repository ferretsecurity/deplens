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

var bootBuildpackID = regexp.MustCompile(`^([a-z0-9][a-z0-9._-]*/[a-z0-9][a-z0-9._-]*)@([0-9A-Za-z][0-9A-Za-z._+-]*)$`)

func appendMavenBootImage(deps []DependencyReference, incomplete []string, image mavenBootImage, group string, relationship Relationship, plugin string, properties mavenInterpolationProperties) ([]DependencyReference, []string) {
	add := func(field, raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		value, resolved := resolveMavenValue(raw, properties)
		source := group + ".image." + field
		if field == "buildpacks" && strings.HasPrefix(value, "urn:cnb:builder:") {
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
	if buildpack {
		if match := bootBuildpackID.FindStringSubmatch(value); match != nil {
			return DependencyReference{PackageType: "buildpacks-registry", Name: match[1], Version: match[2], OriginKind: OriginRegistry}, true
		}
	}
	image := strings.TrimPrefix(value, "docker://")
	if _, err := reference.Parse(image); err != nil {
		return DependencyReference{}, false
	}
	return dockerImageDependency(image)
}
