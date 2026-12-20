package analyze

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
)

type fvmParser struct{}

func newFVMParser(struct{}) (sourceAnalyzer, error) { return fvmParser{}, nil }

var fvmSDK = regexp.MustCompile(`^(?:[0-9]+\.[0-9]+\.[0-9]+|stable|beta|dev|master)$`)

func (fvmParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var key string
	switch filepath.Base(path) {
	case ".fvmrc":
		key = "flutter"
	case "fvm_config.json":
		if filepath.Base(filepath.Dir(path)) != ".fvm" {
			return sourceAnalyzerResult{}, nil
		}
		key = "flutterSdkVersion"
	default:
		return sourceAnalyzerResult{}, nil
	}
	var config map[string]any
	if err := json.Unmarshal(content, &config); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse FVM configuration %q: %w", path, err)
	}
	value, _ := config[key].(string)
	if !fvmSDK.MatchString(value) {
		return sourceAnalyzerResult{}, nil
	}
	dep := DependencyReference{
		Name: "flutter/flutter", PackageType: "github", Raw: value, VersionConstraint: value,
		SourceGroup: key, Scope: ScopeBuild, Relationship: RelationshipDirect,
	}
	return semanticAnalyzerResult([]DependencyReference{dep}, nil), nil
}
