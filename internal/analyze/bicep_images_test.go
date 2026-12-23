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
	if src.Detector != "bicep-images" || len(src.Dependencies) != 1 || src.Dependencies[0].Name != "example/api" {
		t.Fatal(src)
	}
}
