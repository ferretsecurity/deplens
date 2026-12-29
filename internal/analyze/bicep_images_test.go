package analyze

import "testing"

func TestBicepContainerImageScope(t *testing.T) {
	text := `resource svc 'Microsoft.App/containerApps@2024-03-01' = {
  properties: {
    template: {
      containers: [
        {
          image: 'example/api:2'
        }
        {
          image: '${registry}/dynamic'
        }
      ]
      metadata: {
        image: 'wrong'
      }
    }
  }
}
resource other 'Microsoft.Other/other@2024-03-01' = {
  image: 'wrong'
}`
	result, err := (bicepParser{}).Analyze("fixture.bicep", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, d := range result.Dependencies {
		if d.PackageType != "docker" {
			continue
		}
		count++
		if d.Raw != "example/api:2" || d.SourceGroup != "resource.svc.properties.template.containers.*.image" {
			t.Fatalf("image: %+v", d)
		}
	}
	if count != 1 {
		t.Fatalf("%+v", result)
	}
}

func TestScanBicepImages(t *testing.T) {
	result, err := Scan("../../testdata/bicep-images", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	src := sourceForPath(t, result, "main.bicep")
	if src.Detector != "bicep-images" || len(src.Dependencies) != 2 || src.Analysis.Extraction != ExtractionComplete {
		t.Fatal(src)
	}
	image := dependencyByName(t, src.Dependencies, "example/api")
	if image.PackageType != "docker" || image.Version != "2" || image.Scope != ScopeRuntime {
		t.Fatal(image)
	}
	api := dependencyByName(t, src.Dependencies, "Microsoft.App/containerApps")
	if api.PackageType != "generic" || api.VersionConstraint != "2024-03-01" || api.SourceGroup != "resource.svc" {
		t.Fatal(api)
	}
	only := sourceForPath(t, result, "resources.bicep")
	if only.Detector != "bicep-images" || len(only.Dependencies) != 1 || only.Dependencies[0].Name != "Microsoft.Network/virtualNetworks/subnets" {
		t.Fatal(only)
	}
}
