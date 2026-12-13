package analyze

import "testing"

func TestToxParserScope(t *testing.T) {
	for _, test := range []struct {
		name, input string
		state       ExtractionState
		want        string
		wantErr     bool
	}{
		{"no eligible section", "[tox]\ndeps = unrelated==1\n[testenvironment:lint]\ncommands = pip install unrelated==1\n", "", "", false},
		{"other Tox fields", "[tox]\nrequires = tox==4\n[testenv]\ninstall_command = pip install hidden==1\nconstraints = hidden==1\n[testenv:py{env:PY}]\ndeps = hidden==1\n", "", "", false},
		{"example continuation", "[testenv]\ndescription = an example\n    deps = example==1\n    pip install sample==1\n", "", "", false},
		{"indented peer options", "[testenv]\n  description = an example\n    deps = hidden==1\n  commands = pip install tool==1\n  description2 = more examples\n    pip install hidden==1\n", ExtractionComplete, "tool==1", false},
		{"indented option value", "[testenv:lint]\n\tdeps =\n\t\ttool==1\n\tcommands = python -m pytest {posargs}\n", ExtractionComplete, "tool==1", false},
		{"indented header", "[example]\ntext = examples\n    [testenv]\n    deps = example==1\n", "", "", false},
		{"unselected section headers", "[testenv]\nsetenv = EXAMPLE = 1\n[doc]\n  deps = example==1\n  commands = pip install example==1\n", "", "", false},
		{"nested header in command value", "[testenv]\ncommands =\n    pip install hidden==1\n    [example]\n    pip install hidden==1\n", ExtractionUnsupported, "", false},
		{"ambiguous bracketed section", "[testenv] ; [example]\ndeps = example==1\n", "", "", false},
		{"section and inline option comments", "\ufeff[testenv:QA] ; note\r\ndeps: tool==1 # note\r\n", ExtractionComplete, "tool==1", false},
		{"case-distinct section names", "[tox]\nname = one\n[TOX]\nNAME = two\n[testenv]\ndeps = tool==1\n", ExtractionComplete, "tool==1", false},
		{"default blocks with distinct options", "[DEFAULT] # common\ndescription = default\n[DEFAULT] ; extra\nbase = shared\n[testenv]\ndescription = local\ndeps = tool==1\n", ExtractionComplete, "tool==1", false},
		{"brackets in default header comments", "[DEFAULT] # settings [shared]\nname = one\n[DEFAULT] # settings [shared]\nbase = shared\n[testenv]\ndeps = tool==1\n", ExtractionComplete, "tool==1", false},
		{"Unicode option names", "[DEFAULT]\nI = ASCII i\nİ = dotted i\n[testenv]\ndeps = tool==1\n", ExtractionComplete, "tool==1", false},
		{"Unicode option continuation", "[DEFAULT]\ndescription = multiline\n\u00a0description = continued\n[testenv]\ndeps = tool==1\n", ExtractionComplete, "tool==1", false},
		{"Unicode bracket continuation", "[example]\ntext = multiline\n\u00a0[example]\n[testenv]\ndeps = tool==1\n", ExtractionComplete, "tool==1", false},
		{"Unicode testenv continuation", "[testenv]\ndeps = tool==1\ndescription = an example\n\u00a0[testenv]\n\u00a0deps = example==1\n", ExtractionComplete, "tool==1", false},
		{"Unicode indent on a standalone header", "\u00a0[testenv]\ndeps = tool==1\n", ExtractionComplete, "tool==1", false},
		{"bracket-prefixed option", "[testenv]\ndeps = tool==1\n[example: text\n", ExtractionComplete, "tool==1", false},
		{"literal markers", "[testenv]\ndeps = importlib-resources>=6,<7; python_version < '3.10'\n", ExtractionComplete, "importlib-resources>=6,<7; python_version < '3.10'", false},
		{"dynamic requirement", "[testenv]\ndeps = tool=={env:VERSION}\n", ExtractionUnsupported, "", false},
		{"unsupported interpolation", "[testenv]\ndeps = %(requirements)s\n  hidden==${VERSION}\n  hidden=={env:VERSION:1}\n", ExtractionUnsupported, "", false},
		{"invalid factor prefixes", "[testenv]\ndeps = py310--lint: hidden==1\n  py310,: hidden==1\n  !: hidden==1\n  py310:hidden==1\ncommands = py310,,py311: pip install hidden==1\n", ExtractionUnsupported, "", false},
		{"non-pip envpython commands", "[testenv]\ncommands = {envpython} -m pytest {posargs}\n    '{envpython}' runtests.py\n", ExtractionComplete, "", false},
		{"non-pip substitutions", "[testenv]\ncommands = flake8 {toxinidir}\n    pytest {posargs}\n", ExtractionComplete, "", false},
		{"only requirement directives", "[testenv]\ndeps =\n    -rreqs.txt\n    -c constraints.txt\n", ExtractionUnsupported, "", false},
		{"editable operands are not registry declarations", "[testenv]\ndeps = -e hidden==1\n  --editable=hidden==1\n", ExtractionUnsupported, "", false},
		{"multiline substitution", "[testenv]\ncommands =\n    {env:COMMAND:\n    pip install hidden==1\n    }\ndeps = tool==1\n", ExtractionPartial, "tool==1", false},
		{"continued example", "[testenv]\ncommands = echo \\\n    pip install hidden==1\ndeps = tool==1\n", ExtractionPartial, "tool==1", false},
		{"continued option stays in its own field", "[testenv]\n  commands =\n    pip install hidden==1\n    echo \\\n    pip install hidden==2\n  commands_post = pip install tool==1\n", ExtractionPartial, "tool==1", false},
		{"unclosed quote stays in its own field", "[testenv]\ncommands = echo \"\n  pip install hidden==1\n  example\"\ndeps = tool==1\n", ExtractionPartial, "tool==1", false},
		{"duplicate option", "[testenv]\ndeps = abandoned==1\ndeps = later==2\n", "", "", true},
		{"case variant duplicate option", "[testenv]\n  deps = abandoned==1\n  DEPS = later==2\n", "", "", true},
		{"duplicate option across default blocks", "[DEFAULT] # common\ndescription = first\n[testenv]\ndeps = abandoned==1\n[DEFAULT] ; extra\nDESCRIPTION = second\n", "", "", true},
		{"duplicate ignored option in ignored section", "[testenv]\ndeps = abandoned==1\n[lint]\nname = one\nNAME: two\n", "", "", true},
		{"duplicate brace section", "[testenv:py{311,313}]\ndeps = abandoned==1\n[testenv:py{311,313}]\ndeps = later==2\n", "", "", true},
		{"duplicate section", "[testenv:lint]\ndeps = abandoned==1\n[testenv:lint]\ndeps = later==2\n", "", "", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := (toxParser{}).Analyze("tox.ini", []byte(test.input))
			if (err != nil) != test.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}
			if result.Recognized != (test.state != "") || result.Analysis.Extraction != test.state {
				t.Fatalf("unexpected result: %+v", result)
			}
			if test.want == "" && len(result.Dependencies) != 0 || test.want != "" &&
				(len(result.Dependencies) != 1 || result.Dependencies[0].Raw != test.want) {
				t.Fatalf("unexpected dependencies: %+v", result.Dependencies)
			}
			if (test.state == ExtractionUnsupported || test.state == ExtractionPartial) && len(result.Diagnostics) == 0 {
				t.Fatalf("expected an incomplete extraction diagnostic: %+v", result.Diagnostics)
			}
		})
	}
}

func TestToxLiteralEnvironmentAlternatives(t *testing.T) {
	for _, suffix := range []string{"py{311,313}-vertex-ai", "{py311,py313}-{lint,doc}", "py311-pytorch-{23,214}"} {
		t.Run(suffix, func(t *testing.T) {
			section := "testenv:" + suffix
			input := "[" + section + "]\ndeps =\n  !old: tensorflow==2.12.0\n"
			result, err := (toxParser{}).Analyze("tox.ini", []byte(input))
			if err != nil || len(result.Dependencies) != 1 || result.Analysis.Extraction != ExtractionComplete {
				t.Fatalf("expected one complete literal dependency: %+v, %v", result, err)
			}
			dep := result.Dependencies[0]
			if dep.SourceGroup != section+".deps" || dep.Attributes["tox_factor"] != "!old" || dep.Raw != "tensorflow==2.12.0" {
				t.Fatalf("unexpected literal dependency: %+v", dep)
			}
		})
	}

	for _, suffix := range []string{
		"py{311}", "py{}", "py{,313}", "py{311,}", "py{311,,313}", "py{311, 313}", "py{311,313", "py311,313}",
		"py{{311,313},314}", "py{env:PY,313}", "{env:PY}", "py{311,313}-{env:SUITE}", `py\{311,313}`, "py311,py313",
	} {
		t.Run(suffix, func(t *testing.T) {
			input := "[testenv:" + suffix + "]\ndeps = hidden==1\n[testenv:lint]\ndeps = visible==2\n"
			result, err := (toxParser{}).Analyze("tox.ini", []byte(input))
			if err != nil || len(result.Dependencies) != 1 || result.Dependencies[0].SourceGroup != "testenv:lint.deps" {
				t.Fatalf("expected only the lint dependency: %+v, %v", result, err)
			}
		})
	}
}

func TestToxPipCommands(t *testing.T) {
	for _, test := range []struct {
		command, want string
		complete      bool
	}{
		{`pip install tool==1`, "tool==1", true},
		{`python3.11 -m pip install tool[cli]>=1`, "tool[cli]>=1", true},
		{`pip3.11 install --quiet -- tool==1`, "tool==1", true},
		{`pip install -rr.txt --constraint=c.txt tool==1`, "tool==1", false},
		{`pip install --requirement r.txt -c c.txt tool==1`, "tool==1", false},
		{`pip install -cr.txt --requirement=r.txt tool==1`, "tool==1", false},
		{`pip install -r tool`, "", false},
		{`pip install --constraint=tool`, "", false},
		{`pip install -r=`, "", false},
		{`pip install tool==1 -c`, "", false},
		{`pip install tool==1 --constraint=`, "", false},
		{`pip install -r --dry-run false-positive==1`, "", false},
		{`pip install -r && pip install false-positive==1`, "", false},
		{`pip install --dry-run tool==1`, "", true},
		{`pip install tool==1 --dry-run`, "", true},
		{`pip install --requirement r.txt tool==1 --dry-run`, "", true},
		{`pip install -- --dry-run tool==1`, "", false},
		{`pip install tool==1 --dry-ru`, "", false},
		{`pip install tool==1 ${PIP_OPTS}`, "", false},
		{`pip install tool==1 {posargs}`, "", false},
		{`{envpython} -m pytest {posargs}`, "", true},
		{`'{envpython}' run_tests.py`, "", true},
		{`{envpython} -m pip check`, "", true},
		{`{envpython} -m pip install tool==1`, "", false},
		{`'{envpython}' -m pip install tool==1`, "", false},
		{`{envpython} -m pip {posargs}`, "", false},
		{`{envpython} {env:PY_ARGS} tool==1`, "", false},
		{`{envpython} -m {env:PIP} install tool==1`, "", false},
		{`python -m {env:PIP} install tool==1`, "", false},
		{`pip {env:SUBCOMMAND} tool==1`, "", false},
		{"pip install tool==1 `echo --dry-run`", "", false},
		{`pip install tool==1 || echo no`, "", false},
		{`pip install "tool # not a comment"`, "", false},
		{`pip install "tool --hash=sha256:x"`, "", false},
		{`pip install -- "-e tool==1"`, "", false},
		{`pip install tool==bad-version`, "", false},
		{`pip install example.tar.bz2`, "", false},
		{`pip install tool@https://example.test/tool.whl`, "", false},
		{`echo "pip install tool==1"`, "", true},
		{`sh -c 'pip install tool==1'`, "", true},
		{`uv pip install tool==1`, "", true},
		{`./pip install tool==1`, "", true},
		{`/usr/local/bin/pip install tool==1`, "", true},
		{`pip-compile install tool==1`, "", true},
		{`pip.exe install tool==1`, "", true},
		{`python3 -m piptools install tool==1`, "", true},
		{`pip download tool==1`, "", true},
	} {
		t.Run(test.command, func(t *testing.T) {
			args, ok := splitPyRequirementsOptionWords(test.command)
			if !ok {
				t.Fatalf("test command could not be split: %q", test.command)
			}
			deps, complete := toxPipInstall(test.command, args)
			if complete != test.complete || test.want == "" && len(deps) != 0 ||
				test.want != "" && (len(deps) != 1 || deps[0].Raw != test.want) {
				t.Fatalf("unexpected references and completion (%+v, %t)", deps, complete)
			}
		})
	}
}
