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
	model mavenPOMModel
	valid bool
}

func (resolver *mavenParentResolver) properties(path string, model mavenPOMModel) mavenProperties {
	relative, err := filepath.Rel(resolver.root.Name(), path)
	if err != nil || !filepath.IsLocal(relative) {
		return nil
	}
	canonical, _, ok := resolver.localPath(relative)
	if !ok {
		return nil
	}
	properties, _ := resolver.inheritedProperties(canonical, model, make(map[string]bool), 0)
	return properties
}

func (resolver *mavenParentResolver) inheritedProperties(path string, model mavenPOMModel, visiting map[string]bool, depth int) (mavenProperties, bool) {
	if visiting[path] {
		return nil, false
	}
	visiting[path] = true
	if strings.TrimSpace(model.Parent.GroupID) == "" || strings.TrimSpace(model.Parent.ArtifactID) == "" || strings.TrimSpace(model.Parent.Version) == "" {
		return nil, true
	}
	relative := "../pom.xml"
	if model.Parent.RelativePath != nil {
		relative = filepath.FromSlash(strings.TrimSpace(*model.Parent.RelativePath))
		if relative == "" {
			return nil, true
		}
	}
	if filepath.IsAbs(relative) || filepath.VolumeName(relative) != "" {
		return nil, true
	}
	parentPath, info, ok := resolver.localPath(filepath.Dir(path) + string(filepath.Separator) + relative)
	if !ok {
		return nil, true
	}
	if info.IsDir() {
		parentPath, info, ok = resolver.localPath(parentPath + string(filepath.Separator) + "pom.xml")
		if !ok {
			return nil, true
		}
	}
	if !info.Mode().IsRegular() {
		return nil, true
	}
	if depth >= maxMavenParentDepth {
		return nil, false
	}
	parent, exists := resolver.models[parentPath]
	if !exists {
		content, err := readRegularFile(resolver.root, parentPath)
		var parsed struct {
			XMLName xml.Name `xml:"project"`
			mavenPOMModel
		}
		if err == nil {
			err = xml.Unmarshal(content, &parsed)
		}
		parent.model = parsed.mavenPOMModel
		parent.valid = err == nil && parsed.XMLName.Local == "project"
		resolver.models[parentPath] = parent
	}
	if !parent.valid {
		return nil, true
	}
	inherited, valid := resolver.inheritedProperties(parentPath, parent.model, visiting, depth+1)
	if !valid {
		return nil, false
	}
	parentProperties := mavenPOMProperties(parent.model, inherited, nil)
	childProperties := mavenPOMProperties(model, nil, nil)
	coordinates := [][2]string{
		{model.Parent.GroupID, parentProperties["project.groupId"]},
		{model.Parent.ArtifactID, parentProperties["project.artifactId"]},
		{model.Parent.Version, parentProperties["project.version"]},
	}
	for _, coordinate := range coordinates {
		wanted, wantedOK := resolveMavenValue(coordinate[0], childProperties)
		actual, actualOK := resolveMavenValue(coordinate[1], parentProperties)
		if !wantedOK || !actualOK || wanted == "" || wanted != actual {
			return nil, true
		}
	}
	properties := make(mavenProperties, len(inherited)+len(parent.model.Properties))
	maps.Copy(properties, inherited)
	maps.Copy(properties, parent.model.Properties)
	return properties, true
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
