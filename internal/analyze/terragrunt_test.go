package analyze

import "testing"

func TestTerragruntModule(t *testing.T) {
	for _, tc := range []struct{ raw, name, subdir, version string }{
		{"tfr://registry.terraform.io/Azure/network/azurerm//modules/one?version=0.1.2", "Azure/network/azurerm", "modules/one", "0.1.2"},
		{"tfr://registry.example.org/org/app/aws", "registry.example.org/org/app/aws", "", ""},
		{"tfr:///org/app/aws?version=%3E%3D%201.0", "org/app/aws", "", ">= 1.0"},
	} {
		d, ok := terragruntModule(tc.raw)
		if !ok || d.Name != tc.name || d.Raw != tc.raw || d.OriginKind != OriginRegistry || d.Attributes["source_path"] != tc.subdir || d.VersionConstraint != tc.version {
			t.Fatal(tc, d)
		}
	}
	for _, raw := range []string{"tfr:///org/app", "tfr:///org/app/aws?version=", "tfr:///org/app/aws?version=1&version=2", "tfr://token@registry.example.org/org/app/aws", "tfr:///org/app/aws//", "tfr:///org/app/aws?ref=v1", "https://example.org/path", "."} {
		if d, ok := terragruntModule(raw); ok {
			t.Fatal(raw, d)
		}
	}
}

func TestTerragruntSourceContext(t *testing.T) {
	for _, body := range []string{
		`locals { source = "../unused" }`,
		`terraform "label" { source = "../unused" }`,
		"other {\n terraform { source = \"../unused\" }\n}",
		`terraform { extra_arguments = [] }`,
	} {
		got, err := (terragruntParser{}).Analyze("terragrunt.hcl", []byte(body))
		if err != nil || got.Recognized {
			t.Fatal(body, got, err)
		}
	}
	for _, body := range []string{
		`terraform { source = "${get_terragrunt_dir()}/module" }`,
		"terraform { source = \"../one\" }\nterraform { source = \"../two\" }",
	} {
		got, err := (terragruntParser{}).Analyze("terragrunt.hcl", []byte(body))
		if err != nil || got.Analysis.Extraction != ExtractionUnsupported || len(got.Dependencies) != 0 {
			t.Fatal(got, err)
		}
	}
	if _, err := (terragruntParser{}).Analyze("terragrunt.hcl", []byte("terraform {")); err == nil {
		t.Fatal("expected parse error")
	}
}
