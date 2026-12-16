package analyze

import "testing"

func TestCloudFormationImages(t *testing.T) {
	for _, tc := range []struct{ kind, properties string }{
		{"AWS::AppRunner::Service", `{"SourceConfiguration":{"ImageRepository":{"ImageIdentifier":"app:1"}}}`},
		{"AWS::Batch::JobDefinition", `{"ContainerProperties":{"Image":"app:1"}}`},
		{"AWS::Batch::JobDefinition", `{"NodeProperties":{"NodeRangeProperties":[{"Container":{"Image":"app:1"}}]}}`},
		{"AWS::CodeBuild::Project", `{"Environment":{"Image":"app:1"}}`},
		{"AWS::Lightsail::Container", `{"ContainerServiceDeployment":{"Containers":[{"Image":"app:1"}]}}`},
		{"AWS::SageMaker::Model", `{"PrimaryContainer":{"Image":"app:1"}}`},
		{"AWS::SageMaker::Model", `{"Containers":[{"Image":"app:1"}]}`},
	} {
		content := `{"Resources":{"Unit":{"Type":"` + tc.kind + `","Properties":` + tc.properties + `}}}`
		got, err := (cloudFormationParser{}).Analyze("fixture.json", []byte(content))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Raw != "app:1" {
			t.Errorf("%s: %+v %v", content, got, err)
		}
	}
}
func TestCloudFormationImageScope(t *testing.T) {
	text := `Resources:
  Outside:
    Type: AWS::Other::Resource
    Properties:
      ContainerDefinitions: [{Image: wrong:1}]
  Task:
    Type: AWS::ECS::TaskDefinition
    Properties:
      Image: wrong:2
      ContainerDefinitions:
        - Image: !Ref ImageParameter
        - Image: !Sub 'example:${Tag}'
        - Image: 'bad image'
        - Image: left
          Image: right
        - Image: real:3`
	result, err := (cloudFormationParser{}).Analyze("task.yaml", []byte(text))
	if err != nil || len(result.Dependencies) != 1 || result.Dependencies[0].Raw != "real:3" || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", result, err)
	}
}
