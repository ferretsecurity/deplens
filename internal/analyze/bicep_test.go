package analyze

import "testing"

func TestBicepResourceDeclarations(t *testing.T) {
	result, err := (bicepParser{}).Analyze("main.bicep", []byte(`// /*
var text = 'https://example.org/*'
resource cluster 'Microsoft.Kusto/clusters@2023-08-15' existing =
 if (enabled) {}
  resource db 'Microsoft.Kusto/clusters/databases@2024-02-29-preview' = [for n in names: {}]
resource child 'tables' = {}
`))
	if err != nil || len(result.Dependencies) != 2 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatal(result, err)
	}
	if dependencyByName(t, result.Dependencies, "Microsoft.Kusto/clusters/databases").VersionConstraint != "2024-02-29-preview" {
		t.Fatal(result)
	}
}
func TestBicepIgnoresExamplesAndInvalidTypes(t *testing.T) {
	const decl = "resource demo 'Microsoft.Storage/storageAccounts@2023-05-01' = {}"
	for _, src := range []string{"// " + decl, "/*\n" + decl + "\n*/", "var script = '''\n" + decl + "\n'''", "var script = '''\n" + decl, "resource foo 'Microsoft.Example/demo@2023-02-29' = {}", "resource foo 'Microsoft.Example/demo@${version}' = {}", "resource foo 'Microsoft.Example/demo@2023-05-01' =", "resource foo 'Microsoft.Example/demo@2023-05-01' == {}"} {
		result, err := (bicepParser{}).Analyze("main.bicep", []byte(src))
		if err != nil || len(result.Dependencies) > 0 {
			t.Errorf("%q: %+v %v", src, result, err)
		}
	}
}

func TestBicepProviderVersions(t *testing.T) {
	result, err := (bicepParser{}).Analyze("main.bicep", []byte(`resource child 'Microsoft.Graph/applications/federatedIdentityCredentials@v1.0' = {}
resource app 'Radius.Compute/containers@2025-08-01-preview' = {}
resource other 'Microsoft.Graphical/apps@v1.0' = {}
resource wrong 'Radius.Core/recipePacks@v1.0' = {}
resource invalid 'Radius.Core/recipePacks@2025-02-29' = {}
resource unknown 'Example.Core/demo@2025-01-01' = {}
`))
	if err != nil || len(result.Dependencies) != 2 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatal(result, err)
	}
	if dependencyByName(t, result.Dependencies, "Microsoft.Graph/applications/federatedIdentityCredentials").VersionConstraint != "v1.0" {
		t.Fatal(result)
	}
	if dependencyByName(t, result.Dependencies, "Radius.Compute/containers").VersionConstraint != "2025-08-01-preview" {
		t.Fatal(result)
	}
}
