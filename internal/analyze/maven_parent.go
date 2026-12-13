package analyze

import (
	"encoding/xml"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

const maxMavenParentDepth = 32

type mavenParentResolver struct {
	root    *os.Root
	ignored map[string]struct{}
	models  map[string]mavenParentModelResult
}

type mavenParentModelResult struct {
	model        mavenPOMModel
	dependencies []mavenDependency
	management   mavenDependencyManagement
	valid        bool
}

type mavenInheritedModel struct {
	properties   mavenProperties
	management   []mavenDependencySource
	dependencies []mavenDependencySource
	warning      string
}

func (resolver *mavenParentResolver) inheritance(relative string, model mavenPOMModel) mavenInheritedModel {
	canonical, _, ok := resolver.localPath(relative)
	if !ok {
		return mavenInheritedModel{}
	}
	inherited, _ := resolver.inheritedModel(canonical, model, make(map[string]bool), 0)
	return inherited
}

func (resolver *mavenParentResolver) inheritedModel(path string, model mavenPOMModel, visiting map[string]bool, depth int) (mavenInheritedModel, bool) {
	unavailable := mavenInheritedModel{warning: fmt.Sprintf("%s has an unavailable local parent; inherited dependency declarations may be incomplete", filepath.ToSlash(path))}
	if visiting[path] {
		return unavailable, false
	}
	visiting[path] = true
	if model.Parent == (mavenParent{}) {
		return mavenInheritedModel{}, true
	}
	if strings.TrimSpace(model.Parent.GroupID) == "" || strings.TrimSpace(model.Parent.ArtifactID) == "" || strings.TrimSpace(model.Parent.Version) == "" {
		return unavailable, true
	}
	relative := "../pom.xml"
	if model.Parent.RelativePath != nil {
		relative = filepath.FromSlash(strings.TrimSpace(*model.Parent.RelativePath))
		if relative == "" {
			return unavailable, true
		}
	}
	if filepath.IsAbs(relative) || filepath.VolumeName(relative) != "" {
		return unavailable, true
	}
	parentPath, info, ok := resolver.localPath(filepath.Dir(path) + string(filepath.Separator) + relative)
	if !ok {
		return unavailable, true
	}
	if info.IsDir() {
		parentPath, info, ok = resolver.localPath(parentPath + string(filepath.Separator) + "pom.xml")
		if !ok {
			return unavailable, true
		}
	}
	if !info.Mode().IsRegular() {
		return unavailable, true
	}
	if depth >= maxMavenParentDepth {
		return unavailable, false
	}
	parent, exists := resolver.models[parentPath]
	if !exists {
		content, err := readRegularFile(resolver.root, parentPath)
		var parsed struct {
			XMLName              xml.Name                  `xml:"project"`
			DependencyManagement mavenDependencyManagement `xml:"dependencyManagement"`
			Dependencies         []mavenDependency         `xml:"dependencies>dependency"`
			mavenPOMModel
		}
		if err == nil {
			err = unmarshalMavenPOM(content, &parsed)
		}
		parent.model = parsed.mavenPOMModel
		parent.management = parsed.DependencyManagement
		parent.dependencies = parsed.Dependencies
		parent.valid = err == nil && parsed.XMLName.Local == "project"
		resolver.models[parentPath] = parent
	}
	if !parent.valid {
		return unavailable, true
	}
	inherited, valid := resolver.inheritedModel(parentPath, parent.model, visiting, depth+1)
	if !valid {
		return inherited, false
	}
	parentProperties := mavenPOMProperties(parent.model, inherited.properties, nil)
	childProperties := mavenPOMProperties(model, nil, nil)
	coordinates := []struct{ field, requested string }{
		{"project.groupId", model.Parent.GroupID},
		{"project.artifactId", model.Parent.ArtifactID},
		{"project.version", model.Parent.Version},
	}
	for _, coordinate := range coordinates {
		candidate := parentProperties[coordinate.field].text
		if coordinate.field == "project.version" && strings.TrimSpace(coordinate.requested) == candidate && mavenPropertyExpression.MatchString(candidate) {
			// A shared version expression may be defined only in the parent.
			for name, value := range parentProperties {
				if _, declared := childProperties[name]; !declared {
					childProperties[name] = value
				}
			}
		}
		wanted, wantedOK := resolveMavenValue(coordinate.requested, childProperties)
		actual, actualOK := resolveMavenValue(candidate, parentProperties)
		if !wantedOK || !actualOK || wanted == "" || wanted != actual {
			return unavailable, true
		}
	}
	properties := make(mavenProperties, len(inherited.properties)+len(parent.model.Properties))
	maps.Copy(properties, inherited.properties)
	maps.Copy(properties, parent.model.Properties)
	inherited.properties = properties
	if len(parent.management.Dependencies) > 0 {
		inherited.management = append(inherited.management, mavenDependencySource{parent.management.Dependencies, filepath.ToSlash(parentPath) + "#dependencyManagement"})
	}
	if len(parent.dependencies) > 0 {
		inherited.dependencies = append(inherited.dependencies, mavenDependencySource{parent.dependencies, filepath.ToSlash(parentPath)})
	}
	return inherited, true
}

func (resolver *mavenParentResolver) localPath(name string) (string, fs.FileInfo, bool) {
	if filepath.IsAbs(name) {
		return "", nil, false
	}
	pending := strings.Split(name, string(filepath.Separator))
	segments := make([]string, 0, len(pending))
	for len(pending) > 0 {
		segment := pending[0]
		pending = pending[1:]
		switch segment {
		case "", ".":
			continue
		case "..":
			if len(segments) == 0 {
				return "", nil, false
			}
			segments = segments[:len(segments)-1]
			continue
		}
		candidate := filepath.Join(append(segments, segment)...)
		info, err := resolver.root.Lstat(candidate)
		if err != nil {
			return "", nil, false
		}
		if _, ignored := resolver.ignored[segment]; ignored && (info.IsDir() || len(pending) > 0) {
			return "", nil, false
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return "", nil, false
		}
		if len(pending) > 0 && !info.IsDir() {
			return "", nil, false
		}
		segments = append(segments, segment)
	}
	canonical := filepath.Join(segments...)
	if canonical == "" {
		canonical = "."
	}
	info, err := resolver.root.Stat(canonical)
	return canonical, info, err == nil
}
