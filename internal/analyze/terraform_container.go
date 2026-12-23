package analyze

import (
	"encoding/json"
	"fmt"

	"github.com/hashicorp/hcl/v2/hclsyntax"
)

var terraformImageFields = map[string][]string{
	"aws_apprunner_service":                              {"source_configuration.image_repository.image_identifier"},
	"aws_codebuild_project":                              {"environment.image"},
	"aws_sagemaker_model":                                {"primary_container.image", "container.image"},
	"aws_lightsail_container_service_deployment_version": {"container.image"},
	"google_cloud_run_service":                           {"template.spec.containers.image"},
	"google_cloud_run_v2_service":                        {"template.containers.image"},
	"google_cloud_run_v2_job":                            {"template.template.containers.image"},
	"azurerm_container_group":                            {"container.image", "init_container.image"},
	"azurerm_spring_cloud_container_deployment":          {"image"},
}

func terraformNestedImage(body *hclsyntax.Body, group string, path []string, visit func(*hclsyntax.Body, string, string)) {
	if len(path) == 1 {
		visit(body, group, path[0])
		return
	}
	i := 0
	for _, block := range body.Blocks {
		if block.Type != path[0] || len(block.Labels) > 0 {
			continue
		}
		terraformNestedImage(block.Body, fmt.Sprintf("%s.%s[%d]", group, path[0], i), path[1:], visit)
		i++
	}
}

// Terraform represents ECS and Batch container settings as JSON strings.
// Inspect literal fields inside jsonencode without evaluating sibling expressions.
func terraformJSONImages(body *hclsyntax.Body, kind, group string) ([]DependencyReference, []string) {
	list := kind == "aws_ecs_task_definition"
	field := "container_properties"
	if list {
		field = "container_definitions"
	}
	attr := body.Attributes[field]
	if attr == nil {
		return nil, nil
	}
	group += "." + field
	var deps []DependencyReference
	var issues []string
	add := func(i int, raw string) {
		label := group
		if list {
			label += fmt.Sprintf("[%d]", i)
		}
		label += ".image"
		if dep, ok := literalContainerImage(raw, label); ok {
			deps = append(deps, dep)
		} else {
			issues = append(issues, label+" is not a literal registry image")
		}
	}
	if call, ok := attr.Expr.(*hclsyntax.FunctionCallExpr); ok && call.Name == "jsonencode" && len(call.Args) == 1 && !call.ExpandFinal {
		items := call.Args
		if list {
			tuple, ok := items[0].(*hclsyntax.TupleConsExpr)
			if !ok {
				return nil, nil
			}
			items = tuple.Exprs
		}
		for i, item := range items {
			obj, ok := item.(*hclsyntax.ObjectConsExpr)
			if !ok {
				continue
			}
			var image hclsyntax.Expression
			for _, pair := range obj.Items {
				key, known := terraformLiteralString(pair.KeyExpr)
				if !known || key == "image" && image != nil {
					image = nil
					break
				}
				if key == "image" {
					image = pair.ValueExpr
				}
			}
			if image != nil {
				raw, _ := terraformLiteralString(image)
				add(i, raw)
			}
		}
	} else if raw, ok := terraformLiteralString(attr.Expr); ok {
		var items []map[string]any
		if list {
			if json.Unmarshal([]byte(raw), &items) != nil {
				return nil, nil
			}
		} else {
			var obj map[string]any
			if json.Unmarshal([]byte(raw), &obj) != nil {
				return nil, nil
			}
			items = []map[string]any{obj}
		}
		for i, item := range items {
			if value, exists := item["image"]; exists {
				text, _ := value.(string)
				add(i, text)
			}
		}
	}
	return deps, issues
}
