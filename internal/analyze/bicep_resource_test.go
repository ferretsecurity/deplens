package analyze

import "testing"

func TestBicepLiteralResourceAPIs(t *testing.T) {
	const input = `resource existingNetwork 'Microsoft.Network/virtualNetworks@2024-01-01' existing = {}
resource alerts 'Example.Monitoring/monitors/tagRules@2024-02-29-preview' = [for name in names: {
  name: name
}]
resource app 'Microsoft.Graph/applications@v1.0' = if (enabled) {}
`
	got, err := (bicepParser{resourceAPIs: true}).Analyze("main.bicep", []byte(input))
	if err != nil || len(got.Dependencies) != 3 || got.Analysis.Extraction != ExtractionComplete {
		t.Fatal(got, err)
	}
	for _, tc := range []struct{ symbol, name, version string }{
		{"existingNetwork", "Microsoft.Network/virtualNetworks", "2024-01-01"},
		{"alerts", "Example.Monitoring/monitors/tagRules", "2024-02-29-preview"},
		{"app", "Microsoft.Graph/applications", "v1.0"},
	} {
		d := dependencyByName(t, got.Dependencies, tc.name)
		if d.PackageType != "generic" || d.Name != tc.name || d.Raw != tc.name+"@"+tc.version || d.VersionConstraint != tc.version ||
			d.Version != "" || d.OriginKind != "" || d.SourceGroup != "resource."+tc.symbol || d.Relationship != RelationshipDirect || d.Scope != ScopeBuild {
			t.Errorf("%+v", d)
		}
	}

	images, err := (bicepParser{}).Analyze("images.bicep", []byte(input))
	if err != nil || images.Recognized {
		t.Fatal(images, err)
	}
}

func TestBicepIgnoresNonliteralAndCommentedResources(t *testing.T) {
	const input = `// resource example 'Microsoft.Network/virtualNetworks@2024-01-01' = {}
/*
resource hidden 'Microsoft.Network/virtualNetworks@2024-01-01' = {}
*/
var example = '''
resource quoted 'Microsoft.Network/virtualNetworks@2024-01-01' = {}
'''
var sample = 'Microsoft.Network/virtualNetworks@2024-01-01'
resource unknown 'Microsoft.Network/virtualNetworks@${version}' = {}
resource templated '${provider}/virtualNetworks@2024-01-01' = {}
resource invalidDate 'Microsoft.Network/virtualNetworks@2023-02-29' = {}
resource relative 'subnets@2024-01-01' = {}
resource withoutVersion 'Microsoft.Network/virtualNetworks' = {}
resource missingBody 'Microsoft.Network/virtualNetworks@2024-01-01'
`
	got, err := (bicepParser{resourceAPIs: true}).Analyze("main.bicep", []byte(input))
	if err != nil || got.Recognized || len(got.Dependencies) != 0 {
		t.Fatal(got, err)
	}
}
