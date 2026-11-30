package analyze

import (
	"testing"
)

func TestCINPMPackages(t *testing.T) {
	cases := []struct {
		script  string
		names   []string
		partial bool
	}{
		{`npm install -g eslint@"<9.0"`, []string{"eslint@<9.0"}, false},
		{`if test "$TRAVIS_NODE_VERSION" = stable; then npm install coveralls@2; fi`, []string{"coveralls@2"}, false},
		{`corepack enable && corepack prepare pnpm@8.15.9 --activate`, []string{"pnpm@8.15.9"}, false},
		{`sudo npm install -g newman && npm install netlify-cli -g`, []string{"newman@*", "netlify-cli@*"}, false},
		{`npx xo --fix src`, []string{"xo@*"}, false},
		{`npx --package=@scope/tool@^2 --package=other@latest tool --flag`, []string{"@scope/tool@^2", "other@latest"}, false},
		{`npm install alias@npm:@scope/real@^2`, []string{"@scope/real@^2"}, false},
		{`npm install --registry https://example.test -- @scope/pkg@1.2.3`, []string{"@scope/pkg@1.2.3"}, false},
		{`npm install safe@1 "$PACKAGE"`, []string{"safe@1"}, true},
		{`npm install pkg@$VERSION`, nil, true},
		{`npm install --unknown value`, nil, true},
		{`npm install ./local`, nil, true},
		{`corepack prepare not-a-manager@1 --activate`, nil, true},
		{`npm --version`, nil, false},
		{`npm install`, nil, false},
		{`npm ci && npm run test`, nil, false},
		{`echo 'npm install fake'; cat <<'DATA'
npm install fake
DATA`, nil, false},
		{`npm() { echo fake; }; npm install fake`, nil, false},
		{`npm install ${{ matrix.package }}`, nil, true},
	}
	for _, tt := range cases {
		t.Run(tt.script, func(t *testing.T) {
			packages := ciCommandPackages(tt.script, "job.script[0]", commandNPM)
			deps, warnings := packages.dependencies, packages.warnings
			if len(deps) != len(tt.names) || (len(warnings) > 0) != tt.partial {
				t.Fatalf("deps=%+v warnings=%v", deps, warnings)
			}
			for i, dep := range deps {
				if dep.Name+"@"+dep.VersionConstraint != tt.names[i] || dep.Version != "" || dep.PackageType != "npm" || dep.Scope != ScopeBuild || dep.SourceGroup != "job.script[0]" || dep.Relationship != RelationshipDirect {
					t.Fatalf("dep=%+v", dep)
				}
			}
		})
	}
}

func TestCINPMWorkflowShells(t *testing.T) {
	for _, defaults := range []string{"defaults:\n  run:\n    shell: pwsh\n", ""} {
		content := defaults + `jobs:
  build:
    defaults:
      run:
        shell: pwsh
    steps:
      - run: npm install computed
      - run: npm install literal@^2
        shell: bash
`
		got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(content))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "literal" || got.Analysis.Extraction != ExtractionPartial {
			t.Fatalf("got=%+v err=%v", got, err)
		}
	}
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte("defaults:\n  run:\n    shell: pwsh\njobs:\n  build:\n    steps:\n      - run: npm install computed\n"))
	if err != nil || len(got.Dependencies) != 0 || len(got.Diagnostics) != 1 {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}

func TestCINPMUnresolvedOnlyAndComposite(t *testing.T) {
	got, err := (gitlabCIParser{}).Analyze(".gitlab-ci.yml", []byte("build:\n  script: npm install $PACKAGE\n"))
	if err != nil || !got.Recognized || got.Analysis.Extraction != ExtractionUnsupported || len(got.Diagnostics) != 1 {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	got, err = (githubActionsActionParser{}).Analyze("action.yml", []byte("runs:\n  using: composite\n  steps:\n    - shell: bash\n      run: npx --package=alias@npm:@scope/real@^2 real --flag\n"))
	if err != nil || len(got.Dependencies) != 1 {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	dep := got.Dependencies[0]
	if dep.Raw != "alias@npm:@scope/real@^2" || dep.Attributes["declared_name"] != "alias" || dep.SourceGroup != "runs.steps[0].run" {
		t.Fatalf("dep=%+v", dep)
	}
}
