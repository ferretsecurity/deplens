package analyze

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestBunLockFixturesExtractResolvedDependencies(t *testing.T) {
	testCases := []struct {
		name       string
		fixtureDir string
		want       []DependencyReference
	}{
		{
			name:       "version 0",
			fixtureDir: "bun-lock-v0",
			want: []DependencyReference{
				{PackageType: "npm", Raw: "@jridgewell/gen-mapping@0.3.5", Name: "@jridgewell/gen-mapping", Version: "0.3.5"},
				{PackageType: "npm", Raw: "mime@1.6.0", Name: "mime", Version: "1.6.0", SourceGroup: "dependencies"},
				{PackageType: "npm", Raw: "mime@3.0.0", Name: "mime", Version: "3.0.0", SourceGroup: "dependencies"},
				{PackageType: "npm", Raw: "@types/bun@1.1.13", Name: "@types/bun", Version: "1.1.13", SourceGroup: "devDependencies"},
			},
		},
		{
			name:       "runtime and development dependencies",
			fixtureDir: "bun-lock-runtime-and-dev",
			want: []DependencyReference{
				{PackageType: "npm", Raw: "scheduler@0.27.0", Name: "scheduler", Version: "0.27.0"},
				{PackageType: "npm", Raw: "react@19.2.3", Name: "react", Version: "19.2.3", SourceGroup: "dependencies"},
				{PackageType: "npm", Raw: "react-dom@19.2.3", Name: "react-dom", Version: "19.2.3", SourceGroup: "dependencies"},
				{PackageType: "npm", Raw: "@types/node@22.14.0", Name: "@types/node", Version: "22.14.0", SourceGroup: "devDependencies"},
			},
		},
		{
			name:       "version 2",
			fixtureDir: "bun-lock-v2",
			want: []DependencyReference{
				{PackageType: "npm", Raw: "@types/node@26.6.3", Name: "@types/node", Version: "26.6.3"},
				{PackageType: "npm", Raw: "bun-types@1.4.2", Name: "bun-types", Version: "1.4.2"},
				{PackageType: "npm", Raw: "undici-types@8.9.0", Name: "undici-types", Version: "8.9.0"},
				{PackageType: "npm", Raw: "postgres@3.4.9", Name: "postgres", Version: "3.4.9", SourceGroup: "dependencies"},
				{PackageType: "npm", Raw: "@types/bun@1.4.2", Name: "@types/bun", Version: "1.4.2", SourceGroup: "devDependencies"},
			},
		},
		{
			name:       "version 3 package shapes",
			fixtureDir: "bun-lock-v3",
			want: []DependencyReference{
				{PackageType: "npm", Raw: "@example/ui@workspace:packages/ui", Name: "@example/ui", Version: "workspace:packages/ui"},
				{PackageType: "npm", Raw: "xlsx@https://cdn.sheetjs.com/xlsx-0.20.3/xlsx-0.20.3.tgz", Name: "xlsx", Version: "https://cdn.sheetjs.com/xlsx-0.20.3/xlsx-0.20.3.tgz"},
				{PackageType: "npm", Raw: "react@19.2.0", Name: "react", Version: "19.2.0", SourceGroup: "dependencies"},
				{PackageType: "npm", Raw: "react@19.2.4", Name: "react", Version: "19.2.4", SourceGroup: "dependencies"},
				{PackageType: "npm", Raw: "@types/node@22.14.0", Name: "@types/node", Version: "22.14.0", SourceGroup: "devDependencies"},
				{PackageType: "npm", Raw: "@types/node@26.6.3", Name: "@types/node", Version: "26.6.3", SourceGroup: "devDependencies"},
			},
		},
		{
			name:       "configuration version",
			fixtureDir: "bun-lock-config-version",
			want: []DependencyReference{
				{PackageType: "npm", Raw: "bson@7.2.0", Name: "bson", Version: "7.2.0"},
				{PackageType: "npm", Raw: "mongodb@7.0.0", Name: "mongodb", Version: "7.0.0"},
				{PackageType: "npm", Raw: "mongoose@9.2.1", Name: "mongoose", Version: "9.2.1", SourceGroup: "dependencies"},
			},
		},
		{
			name:       "development and peer dependencies",
			fixtureDir: "bun-lock-dev-and-peer",
			want: []DependencyReference{
				{PackageType: "npm", Raw: "bun-types@1.2.21", Name: "bun-types", Version: "1.2.21"},
				{PackageType: "npm", Raw: "@types/bun@1.2.21", Name: "@types/bun", Version: "1.2.21", SourceGroup: "devDependencies"},
				{PackageType: "npm", Raw: "bun-plugin-dts@0.3.0", Name: "bun-plugin-dts", Version: "0.3.0", SourceGroup: "devDependencies"},
				{PackageType: "npm", Raw: "typescript@5.9.2", Name: "typescript", Version: "5.9.2", SourceGroup: "peerDependencies"},
			},
		},
	}

	ruleset := mustLoadDefaultRules(t)
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "javascript", tc.fixtureDir), nil, ruleset)
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("sources = %+v, want one", result.Sources)
			}
			source := result.Sources[0]
			if source.Detector != "js-bun-lock" || source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
				t.Fatalf("source = %+v", source)
			}
			if !reflect.DeepEqual(source.Dependencies, tc.want) {
				t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, tc.want)
			}
		})
	}
}

func TestBunLockParserReturnsConclusiveEmptyForEmptyPackages(t *testing.T) {
	parser, err := newBunLockParser(bunLockMatcherConfig{})
	if err != nil {
		t.Fatalf("newBunLockParser: %v", err)
	}

	result, err := parser.Analyze("bun.lock", []byte(`{"lockfileVersion": 1, "packages": {}}`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if !result.Recognized || result.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) || len(result.Dependencies) != 0 {
		t.Fatalf("result = %+v", result)
	}
}

func TestBunLockParserRequiresSupportedVersion(t *testing.T) {
	tests := []struct {
		name         string
		versionField string
	}{
		{name: "missing"},
		{name: "null", versionField: `"lockfileVersion": null, `},
		{name: "unsupported", versionField: `"lockfileVersion": 4, `},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := []byte(`{` + tt.versionField + `"packages": {"foo": ["foo@1.0.0", "", {}]}}`)
			result, err := (bunLockParser{}).Analyze("bun.lock", content)
			if err != nil {
				t.Fatalf("Analyze: %v", err)
			}
			if result.Recognized || len(result.Dependencies) != 0 {
				t.Fatalf("result = %+v, want unrecognized source with no dependencies", result)
			}
		})
	}
}
