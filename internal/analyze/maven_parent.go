package analyze

import (
	"encoding/xml"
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
	model      mavenPOMModel
	management mavenDependencyManagement
	valid      bool
}

type mavenInheritedModel struct {
	properties mavenProperties
	management []mavenManagementSource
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
	if visiting[path] {
		return mavenInheritedModel{}, false
	}
	visiting[path] = true
	if strings.TrimSpace(model.Parent.GroupID) == "" || strings.TrimSpace(model.Parent.ArtifactID) == "" || strings.TrimSpace(model.Parent.Version) == "" {
		return mavenInheritedModel{}, true
	}
	relative := "../pom.xml"
	if model.Parent.RelativePath != nil {
		relative = filepath.FromSlash(strings.TrimSpace(*model.Parent.RelativePath))
		if relative == "" {
			return mavenInheritedModel{}, true
		}
	}
	if filepath.IsAbs(relative) || filepath.VolumeName(relative) != "" {
		return mavenInheritedModel{}, true
	}
	parentPath, info, ok := resolver.localPath(filepath.Dir(path) + string(filepath.Separator) + relative)
	if !ok {
		return mavenInheritedModel{}, true
	}
	if info.IsDir() {
		parentPath, info, ok = resolver.localPath(parentPath + string(filepath.Separator) + "pom.xml")
		if !ok {
			return mavenInheritedModel{}, true
		}
	}
	if !info.Mode().IsRegular() {
		return mavenInheritedModel{}, true
	}
	if depth >= maxMavenParentDepth {
		return mavenInheritedModel{}, false
	}
	parent, exists := resolver.models[parentPath]
	if !exists {
		content, err := readRegularFile(resolver.root, parentPath)
		var parsed struct {
			XMLName              xml.Name                  `xml:"project"`
			DependencyManagement mavenDependencyManagement `xml:"dependencyManagement"`
			mavenPOMModel
		}
		if err == nil {
			err = xml.Unmarshal(content, &parsed)
		}
		parent.model = parsed.mavenPOMModel
		parent.management = parsed.DependencyManagement
		parent.valid = err == nil && parsed.XMLName.Local == "project"
		resolver.models[parentPath] = parent
	}
	if !parent.valid {
		return mavenInheritedModel{}, true
	}
	inherited, valid := resolver.inheritedModel(parentPath, parent.model, visiting, depth+1)
	if !valid {
		return mavenInheritedModel{}, false
	}
	parentProperties := mavenPOMProperties(parent.model, inherited.properties, nil)
	childProperties := mavenPOMProperties(model, nil, nil)
	coordinates := []struct{ field, requested string }{
		{"project.groupId", model.Parent.GroupID},
		{"project.artifactId", model.Parent.ArtifactID},
		{"project.version", model.Parent.Version},
	}
	for _, coordinate := range coordinates {
		candidate := parentProperties[coordinate.field]
		if coordinate.field == "project.version" && strings.TrimSpace(coordinate.requested) == candidate {
			// A shared CI-friendly version expression may be defined only in the parent.
			for _, name := range []string{"revision", "sha1", "changelist"} {
				if _, declared := childProperties[name]; !declared {
					childProperties[name] = parentProperties[name]
				}
			}
		}
		wanted, wantedOK := resolveMavenValue(coordinate.requested, childProperties)
		actual, actualOK := resolveMavenValue(candidate, parentProperties)
		if !wantedOK || !actualOK || wanted == "" || wanted != actual {
			return mavenInheritedModel{}, true
		}
	}
	properties := make(mavenProperties, len(inherited.properties)+len(parent.model.Properties))
	maps.Copy(properties, inherited.properties)
	maps.Copy(properties, parent.model.Properties)
	management := append(inherited.management, mavenManagementSource{parent.management.Dependencies, filepath.ToSlash(parentPath) + "#dependencyManagement"})
	return mavenInheritedModel{properties: properties, management: management}, true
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
