package analyze

import (
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestDockerfileNPMPackages(t *testing.T) {
	for _, tt := range []struct {
		name, recipe string
		want         []string
		partial      bool
	}{
		{"installs", `RUN npm install -g corepack@latest csslint sass && npm i @scope/tool@^2`, []string{"@scope/tool@^2", "corepack@latest", "csslint", "sass"}, false},
		{"activation", `RUN corepack enable && corepack prepare pnpm@9.15.4 --activate`, []string{"pnpm@9.15.4"}, false},
		{"exec", `RUN ["npm", "install", "-g", "esbuild@0.25.10"]`, []string{"esbuild@0.25.10"}, false},
		{"heredoc", "RUN <<'SH'\nsfw npm install electron@43 ${npmargs}\nSH", []string{"electron@43"}, true},
		{"dynamic version", `RUN npm install -g "@anthropic-ai/sandbox-runtime@${SRT_VERSION}"`, nil, true},
		{"dynamic", `RUN npm install safe@1 "$PACKAGE"`, []string{"safe@1"}, true},
		{"unknown option", `RUN npm install safe@1 --unknown value`, []string{"safe@1"}, true},
		{"alias and npx", `RUN npm install alias@npm:@scope/real@^2; npx --package=tool@2 tool`, []string{"alias@npm:@scope/real@^2", "tool@2"}, false},
		{"noncommands", "RUN echo 'npm install fake'; npm ci; npm run test; cat <<'DATA'\nnpm install fake\nDATA", nil, false},
		{"shadow", `RUN npm() { echo "$@"; }; npm install fake; /usr/bin/npm install real`, []string{"real"}, false},
		{"custom shell", "SHELL [\"powershell\", \"-Command\"]\nRUN npm install fake\nRUN [\"npm\", \"install\", \"real\"]", []string{"real"}, true},
		{"wrapper options", `RUN sfw --policy policy npm install fake`, nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (dockerfileParser{}).Analyze("Dockerfile", []byte("FROM alpine:3.20\n"+tt.recipe+"\n"))
			if err != nil {
				t.Fatal(err)
			}
			var raws []string
			for _, dep := range got.Dependencies {
				if dep.PackageType != "npm" {
					continue
				}
				raws = append(raws, dep.Raw)
				if dep.Scope != ScopeBuild || dep.SourceGroup != "RUN" || dep.Relationship != RelationshipDirect || dep.OriginKind != OriginRegistry {
					t.Fatalf("metadata: %+v", dep)
				}
				if dep.Raw == "alias@npm:@scope/real@^2" && (dep.Name != "@scope/real" || dep.Attributes["declared_name"] != "alias") {
					t.Fatalf("alias: %+v", dep)
				}
			}
			slices.Sort(raws)
			if !reflect.DeepEqual(raws, tt.want) || (got.Analysis.Extraction == ExtractionPartial) != tt.partial {
				t.Fatalf("raws=%v result=%+v", raws, got)
			}
		})
	}
}

func TestScanDockerfileNPMPackages(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "docker", "npm"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"Dockerfile_build", "Dockerfile_composer", "Dockerfile-artifacts", "web.Dockerfile"} {
		source := sourceForPath(t, result, file)
		found := false
		for _, dep := range source.Dependencies {
			if dep.PackageType == "npm" {
				found = true
			}
		}
		if !found {
			t.Fatalf("no npm references: %+v", source)
		}
	}
}
