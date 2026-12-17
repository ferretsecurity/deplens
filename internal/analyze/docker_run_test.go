package analyze

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestDockerfileRunPackages(t *testing.T) {
	tests := []struct {
		name, recipe string
		want         []string
	}{
		{"login shell", "SHELL [\"bash\",\"--login\",\"-i\",\"-c\"]\nRUN apt install jq", []string{"deb:jq"}},
		{"grouped Bash flags", "SHELL [\"bash\",\"-ceuxo\",\"pipefail\"]\nRUN apk add git", []string{"apk:git"}},
		{"bad shell options", `SHELL ["bash","--login","-no","pipefail","-c"]
RUN apt install fake
SHELL ["bash","-co","noexec"]
RUN apt install fake
SHELL ["bash","-c","echo"]
RUN apt install fake
SHELL ["ash","--login","-c"]
RUN apt install fake`, nil},
		{"called helper", `RUN tools() { apt install jq; }; tools || tools`, []string{"deb:jq"}},
		{"unused helper with chain", `RUN tools() { apt install fake; } && apk add git`, []string{"apk:git"}},
		{"function shadow in chain", `RUN apt() { apk add fake; } && apt install fake`, nil},
		{"local archives", `RUN apt-get install --auto-remove ./cache/*.deb curl; apk add --progress -f /tmp/*.apk bash`, []string{"apk:bash", "deb:curl"}},
		{"patterns", `RUN apt install --upgrade lib-${CUDA/./-} libssl:"$ARCH" jq; apk add --arch=${ARCH} curl`, []string{"apk:curl", "deb:jq"}},
		{"unresolved version suffix", `RUN apk add "python3${VER:+~=${VER}}" py3-pip; apt install redis-tools${VER:+=$VER} curl`, []string{"apk:py3-pip", "deb:curl"}},
		{"unknown valued flags", `RUN apt install --mark-auto=bad fake; apk add --arch=$ARCH fake; apk add --progress=bad fake`, nil},
		{"invalid shell prefix", `RUN echo "apt install fake && echo ${bad.key}"`, nil},
		{"env assignments", `RUN env A= B='two words' _X3=a=b apt-get install -y curl; env apk add git; env LANG=C python3 -m pip install wheel`, []string{"apk:git", "deb:curl", "pypi:wheel"}},
		{"chronic installs", `RUN chronic apt-get -qq install -y g++ curl && chronic apk add jq && chronic pip install requests`, []string{"apk:jq", "deb:curl", "deb:g++", "pypi:requests"}},
		{"chronic exec", `RUN ["chronic","env","LANG=C","apt","install","git"]`, []string{"deb:git"}},
		{"unresolved chronic", `RUN chronic -v apt install wrong; chronic $CMD install wrong; ./chronic apt install wrong; chronic apt remove wrong; chronic() { :; }; chronic apt install wrong`, nil},
		{"wrapped exec", `RUN ["env","LANG=C","eatmydata","apt","install","git"]`, []string{"deb:git"}},
		{"wrapped shell", `RUN sudo env DEBIAN_FRONTEND=noninteractive eatmydata apt-get install --no-install-recommends jq`, []string{"deb:jq"}},
		{"unsupported wrappers", `RUN env; env KEY=val; env -i apt install wrong; env --help=1 apt install wrong; env K=$VAR apt install wrong; env $CMD apt install wrong; eatmydata --help apt install wrong; eatmydata apt remove wrong; ./env apt install wrong`, nil},
		{"shadowed wrappers", `RUN env() { echo "$@"; }; eatmydata() { :; }; env apt install wrong; eatmydata apt install wrong`, nil},
		{"xargs fixed operands", `RUN echo more | xargs apt-get install -y curl wget`, []string{"deb:curl", "deb:wget"}},
		{"xargs options", `RUN xargs -I{} apt-get install fake; xargs "$cmd" install fake; echo xargs apt install fake`, nil},
		{"xargs unsupported command", `RUN xargs apk add fake; xargs apt remove fake; xargs env apt install fake`, nil},
		{"apt switches", `RUN apt-get --quiet=2 install --install-recommends jq; apt install --quiet=weird fake`, []string{"deb:jq"}},
		{"possible flag value", `RUN apt-get install $FLAGS lib=${V} curl; apt install real "$OPT" value keep`, []string{"deb:curl", "deb:keep", "deb:real"}},
		{"variable option consumes pin", `RUN apt-get install -t "target=$V" fake; apt install --unknown "fake=$V"`, nil},
		{"sudo installers", `RUN sudo apt install -y jq; sudo /usr/bin/apt-get install curl=8.0; sudo apk add bash; sudo pip install requests`, []string{"apk:bash", "deb:curl=8.0", "deb:jq", "pypi:requests"}},
		{"sudo exec", `RUN ["sudo","apt-get","install","git"]`, []string{"deb:git"}},
		{"sudo noncommands", `RUN echo sudo apt install fake; sudo -u root apt install fake; sudo "$cmd" install fake; sudo ./apt install fake; sudo; sudo apt remove fake; sudo apt install $FLAGS fake`, nil},
		{"sudo environment", `RUN sudo -E apt install jq; sudo DEBIAN_FRONTEND="noninteractive" apt-get install --allow-remove-essential curl`, []string{"deb:curl", "deb:jq"}},
		{"APK repository", `RUN apk --no-interactive add git@edge nginx@community=1.2-r0`, []string{"apk:git@edge", "apk:nginx@community=1.2-r0"}},
		{"invalid tag", `RUN apk add bad@ @repo bad@@edge bad@edge/more`, nil},
		{"unsupported command forms", `RUN sudo -E -u root apt install nope; sudo KEY=$VAR apt install nope; sudo -E $OPTIONS apt install nope; apk add --virtual .build --unknown bad@edge; apt install a*=1.2* b=* c=2** d=1.2*abc`, nil},
		{"sudo function", `RUN sudo() { echo "$@"; }; sudo apt install fake`, nil},
		{"optional flag", `RUN q=$([ "${DEBUG}" = "yes" ] || echo "-qq") && apt update ${q} && apt install -y -V ${q} git curl`, []string{"deb:curl", "deb:git"}},
		{"optional yes", `RUN opt=$([ "$CI" = true ] && echo --yes) && apt-get install $opt jq`, []string{"deb:jq"}},
		{"valued flag", `RUN opt=$([ "$CI" = true ] && echo -o) && apt-get install $opt fake`, nil},
		{"unresolved option value", `RUN apt-get install -o $value fake; apt --target-release ${dist} install wrong`, nil},
		{"variable as option value", `RUN opt=$([ "$CI" = true ] && echo -q) && apt-get install -o $opt fake`, nil},
		{"reassigned flag", `RUN opt=$([ "$CI" = true ] && echo -q) && opt=-o && apt-get install $opt fake`, nil},
		{"comment substitutions", "RUN apt-get install -y `# compiler tools` gcc `# includes` libc6-dev; apk add `# tools` make", []string{"apk:make", "deb:gcc", "deb:libc6-dev"}},
		{"comment before value", "RUN apt-get install -t `# distribution` stable curl", []string{"deb:curl"}},
		{"nonempty substitutions", "RUN apt install `echo -t` wrong; apt install \"`# quoted`\" wrong; apt install `# attached`suffix wrong", nil},
		{"apt flags", `RUN apt-get -qqUy install jq; apt install -y -V curl; apt-get install --force-yes git`, []string{"deb:curl", "deb:git", "deb:jq"}},
		{"version expansions", `RUN apt install libc6:amd64=$LIBC "jq=${JQ}" curl="$CURL" git=${GIT}`, []string{"deb:curl=$CURL", "deb:git=${GIT}", "deb:jq=${JQ}", "deb:libc6:amd64=$LIBC"}},
		{"unknown operands", `RUN apt install $NAME=$VER; apt install foo=$(echo bad); apt install foo=${BAR:-2}; apt install -o foo=$VERSION; apt install --unknown foo=$VERSION; pip install foo=$VER; apk add foo=$VER`, nil},
		{"quoted pattern", `RUN apt-get install 'kit=2.27.*+cuda12.9'`, []string{"deb:kit=2.27.*+cuda12.9"}},
		{"mixed package patterns", `RUN apt-get install clang-$LLVM_VER cmake "python${PY_VER}-dev" git libflac* jq; apk add postgresql${PG_VERSION}-client bash`, []string{"apk:bash", "deb:cmake", "deb:git", "deb:jq"}},
		{"possible apt option argument", `RUN apt-get install -y $BUILD_DEPS acl curl git`, []string{"deb:curl", "deb:git"}},
		{"possible apk option argument", `RUN apk add --virtual .build-deps ${PACKAGES} autoconf make gcc`, []string{"apk:gcc", "apk:make"}},
		{"flags after skipped argument", `RUN apt install $FLAGS release -o A=B jq; apk add $PKGS value --virtual .build curl`, []string{"apk:curl", "deb:jq"}},
		{"ambiguous flag boundary", `RUN apt install $FLAGS -o value fake; apk add $PKGS --virtual name fake; apt install $FLAGS $OPT fake; apt $FLAGS install fake`, nil},
		{"other expansions", `RUN apt install "$FLAGS" value fake; apk add ${PKGS:-empty} value fake; apt install $(echo x) value fake; pip install $FLAGS value fake`, nil},
		{"end of options", `RUN apt-get install -- $PKGS curl jq`, []string{"deb:curl", "deb:jq"}},
		{"dynamic flags stop extraction", `RUN apt-get install $FLAGS wrong; apt install "${OPTIONS}" wrong; apk add --$FLAG wrong; apt install $(echo x) wrong; apt-get install --unknown lib* wrong; pip install lib* wrong`, nil},
		{"glob version is unresolved", `RUN apt install lib=1.2* real`, []string{"deb:lib=1.2*", "deb:real"}},
		{"unquoted glob", `RUN apt-get install kit=2.27.*`, []string{"deb:kit=2.27.*"}},
		{"ash grouped options", `SHELL ["/bin/ash","-euo","pipefail","-c"]
RUN apk add jq`, []string{"apk:jq"}},
		{"ash options after c", `SHELL ["ash","-e","-x","-c","-o","pipefail"]
RUN apk --no-cache add curl`, []string{"apk:curl"}},
		{"ash no execution", `SHELL ["ash","-eno","pipefail","-c"]
RUN apk add fake
SHELL ["ash","-c","-o","noexec"]
RUN apk add fake
SHELL ["ash","-eo","pipefail"]
RUN apk add fake
SHELL ["ash","-c","echo"]
RUN apk add fake`, nil},
		{"bash grouped options", "SHELL [\"/bin/bash\", \"-Eeuo\", \"pipefail\", \"-xc\"]\nRUN apt install jq", []string{"deb:jq"}},
		{"bash no execution", "SHELL [\"/bin/bash\", \"-eno\", \"pipefail\", \"-c\"]\nRUN apt install fake", nil},
		{"chains", `RUN apt-get update && apt-get install -y jq curl=8.0 && apk add --no-cache bash=5.2 && pip install 'requests==2.32'`, []string{"apk:bash=5.2", "deb:curl=8.0", "deb:jq", "pypi:requests==2.32"}},
		{"executables", `RUN /usr/bin/apt install -y jq; /sbin/apk add bash; /venv/bin/python3.12 -m pip install --no-index -f /dist pyghidra; /usr/bin/pip3.12 install torch`, []string{"apk:bash", "deb:jq", "pypi:pyghidra", "pypi:torch"}},
		{"exec", `RUN ["/usr/bin/pip3", "install", "requests>=2", "--index-url", "https://example.test/simple", "torch"]`, []string{"pypi:requests>=2", "pypi:torch"}},
		{"ambiguous option", `RUN opt=-r; pip install numpy "$opt" requirements.txt; apk add gcc --mystery value`, []string{"apk:gcc", "pypi:numpy"}},
		{"shell arguments", "SHELL [\"/bin/sh\", \"-c\", \"echo\"]\nRUN pip install fake\nSHELL [\"bash\", \"-o\", \"pipefail\", \"-lc\"]\nRUN pip install real --no-warn-script-location", []string{"pypi:real"}},
		{"function shadow", `RUN pip() { echo "$@"; }; pip install fake; /usr/bin/pip install real`, []string{"pypi:real"}},
		{"positions", `RUN echo apt-get install fake; printf '%s' 'pip install fake'; apt-get update; pip download fake; python -c 'pip install fake'`, nil},
		{"options", `RUN apt-get -o A=B install --no-install-recommends -y jq; apk --root /tmp add --virtual .build gcc; pip --proxy http://proxy install -r requirements.txt -c constraints.txt --target /app --find-links /dist --upgrade torch`, []string{"apk:gcc", "deb:jq", "pypi:torch"}},
		{"unknown options", `RUN apt install --mystery possible-value fake; apk add --unknown fake; pip install --unknown fake`, nil},
		{"dynamic", `RUN apt install safe "${PKG}"; apk add safe $PACKAGES; pip install safe "requests==$VERSION"`, []string{"apk:safe", "deb:safe", "pypi:safe"}},
		{"paths", `RUN pip install . ../thing /tmp/pkg dist/pkg.whl pkg.TAR.BZ2 pkg.tgz pkg.tar.xz https://example.test/pkg git+https://example.test/pkg torch; apt install ./local.deb /tmp/file.deb; apk add /tmp/file.apk`, []string{"pypi:torch"}},
		{"quoted words", `RUN pip install 'requests>=2,<3' "httpx[http2]==0.27"; apt install 'libc6:amd64=2.0'`, []string{"deb:libc6:amd64=2.0", "pypi:httpx[http2]==0.27", "pypi:requests>=2,<3"}},
		{"custom shell", "SHELL [\"echo\"]\nRUN pip install fake\nRUN [\"pip\", \"install\", \"real\"]", []string{"pypi:real"}},
		{"duplicate references", "RUN apt install curl; apt-get install curl; apk add curl", []string{"apk:curl", "deb:curl"}},
		{"observed options", "RUN apt install --update -yqq jq; apk add --update curl; pip install --no-cache torch", []string{"apk:curl", "deb:jq", "pypi:torch"}},
		{"heredoc data", "RUN cat <<'DATA'\npip install fake\napt install fake\nDATA\nRUN pip install real\n", []string{"pypi:real"}},
		{"heredoc script", "RUN <<'SH'\napt install -y jq\npip install torch\nSH\n", []string{"deb:jq", "pypi:torch"}},
		{"continuation", "RUN --mount=type=cache,target=/cache apt-get install -y \\\n jq \\\n curl\n", []string{"deb:curl", "deb:jq"}},
		{"short option ambiguity", `RUN pip install -vunknown fake; apt install -yunknown fake; apk add -qunknown fake`, nil},
		{"attached option values", `RUN pip install -rrequirements.txt -f/dist torch; apt -oA=B install jq; apk add -t.build gcc`, []string{"apk:gcc", "deb:jq", "pypi:torch"}},
		{"heredoc substitution data", "RUN cat <<DATA\n$(apt install fake)\nDATA\nRUN pip install real\n", []string{"pypi:real"}},
		{"heredoc script expansion", "RUN <<SH\napt install jq $PACKAGES\npip install torch\nSH\n", []string{"deb:jq", "pypi:torch"}},
		{"redirect-only heredoc data", "RUN true; <<DATA\napt install fake\nDATA\n", nil},
		{"function definitions", `RUN install_deps() { apt install fake; }; pip install real`, []string{"pypi:real"}},
		{"glob and substitutions", "RUN pip install safe req* \"$(echo fake)\" `echo fake`; echo $(apt install nested)", []string{"pypi:safe"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			analyzer, _ := newDockerfileParser(dockerfileMatcherConfig{})
			result, err := analyzer.Analyze("Dockerfile", []byte("FROM scratch\n"+tt.recipe+"\n"))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, dep := range result.Dependencies {
				got = append(got, string(dep.PackageType)+":"+dep.Raw)
				if dep.SourceGroup != "RUN" || dep.Relationship != RelationshipDirect || dep.OriginKind != OriginRegistry {
					t.Errorf("metadata: %+v", dep)
				}
			}
			slices.Sort(got)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestScanDockerfileRunPackages(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Dockerfile"), []byte("FROM --reset=all alpine:3.20\nRUN apk add --no-cache bash=5.2\nRUN pip install 'requests==2.32'\nCOPY --from=busybox:1 /bin/busybox /bin/busybox\n"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 1 {
		t.Fatalf("sources: %+v", result.Sources)
	}
	source := result.Sources[0]
	if source.Analysis.Extraction != ExtractionComplete || len(source.Dependencies) != 4 {
		t.Fatalf("source: %+v", source)
	}
	for _, dep := range source.Dependencies {
		if dep.Raw == "requests==2.32" && (dep.PackageType != "pypi" || dep.VersionConstraint != "==2.32" || dep.VERS != "vers:pypi/2.32") {
			t.Fatalf("requirement: %+v", dep)
		}
	}
}

func TestDockerfileRunPinMetadata(t *testing.T) {
	analyzer, _ := newDockerfileParser(dockerfileMatcherConfig{})
	result, err := analyzer.Analyze("Dockerfile", []byte("FROM scratch\nRUN apt install libc6:amd64=2.36-9; apk add 'bash>=5.2'; pip install 'requests[security]==2.32'\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) != 3 {
		t.Fatalf("dependencies: %+v", result.Dependencies)
	}
	for _, dep := range result.Dependencies {
		if dep.SourceGroup != "RUN" || dep.Scope != ScopeBuild {
			t.Errorf("metadata: %+v", dep)
		}
		switch dep.PackageType {
		case "deb":
			if dep.Name != "libc6:amd64" || dep.VersionConstraint != "=2.36-9" || dep.Version != "" {
				t.Errorf("Debian pin: %+v", dep)
			}
		case "apk":
			if dep.Name != "bash" || dep.VersionConstraint != ">=5.2" {
				t.Errorf("APK constraint: %+v", dep)
			}
		case "pypi":
			if dep.Name != "requests" || dep.VersionConstraint != "==2.32" || dep.Attributes["extras"] != "security" {
				t.Errorf("Python requirement: %+v", dep)
			}
		default:
			t.Errorf("unexpected reference: %+v", dep)
		}
	}
}

func TestScanDockerAptVersionOperands(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "docker", "apt-versions"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, "Dockerfile")
	for name, constraint := range map[string]string{"jq": "", "curl": "=7.88.*", "cmake": "", "git": ""} {
		dep := dependencyByName(t, source.Dependencies, name)
		if dep.PackageType != "deb" || dep.VersionConstraint != constraint || dep.Version != "" || dep.SourceGroup != "RUN" || dep.Scope != ScopeBuild {
			t.Fatalf("%s: %+v", name, dep)
		}
	}
}

func TestScanDockerRepositoryTag(t *testing.T) {
	result, err := Scan("../../testdata/docker/apk-tag", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	dep := dependencyByName(t, sourceForPath(t, result, "Dockerfile").Dependencies, "curl")
	if dep.Raw != "curl@edge=8.0-r0" || dep.PackageType != "apk" || dep.VersionConstraint != "=8.0-r0" || dep.Version != "" {
		t.Fatal(dep)
	}
}

func TestScanAshStageShells(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "Dockerfile"), `FROM scratch AS base
SHELL ["/bin/ash","-eo","pipefail","-c"]
FROM base AS build
RUN apk add build-base
SHELL ["ash","-n","-c"]
FROM build AS disabled
RUN apk add fake
FROM scratch
RUN apk add curl
`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	deps := sourceForPath(t, result, "Dockerfile").Dependencies
	if len(deps) != 2 {
		t.Fatalf("unexpected dependencies %+v", deps)
	}
	for _, name := range []string{"build-base", "curl"} {
		d := dependencyByName(t, deps, name)
		if d.PackageType != "apk" || d.Scope != ScopeBuild || d.SourceGroup != "RUN" {
			t.Fatalf("unexpected package %+v", d)
		}
	}
}

func TestScanDockerSudo(t *testing.T) {
	result, err := Scan("../../testdata/docker-sudo", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	deps := sourceForPath(t, result, "Dockerfile").Dependencies
	if len(deps) != 2 {
		t.Fatal(deps)
	}
	for _, name := range []string{"git", "curl"} {
		d := dependencyByName(t, deps, name)
		if d.PackageType != "deb" || d.Scope != ScopeBuild || d.SourceGroup != "RUN" || d.Version != "" {
			t.Fatal(d)
		}
		if name == "curl" && d.Raw != "curl=$CURL_VERSION" {
			t.Fatal(d)
		}
	}
}

func TestScanDockerWrappedInstallers(t *testing.T) {
	result, err := Scan("../../testdata/docker-wrappers", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	deps := sourceForPath(t, result, "Dockerfile").Dependencies
	if len(deps) != 3 {
		t.Fatal(deps)
	}
	for _, name := range []string{"git", "curl", "g++"} {
		d := dependencyByName(t, deps, name)
		if d.PackageType != "deb" || d.Scope != ScopeBuild || d.SourceGroup != "RUN" || d.Raw != name || d.Relationship != RelationshipDirect {
			t.Fatal(d)
		}
	}
}

func TestDockerTemplateStaticInstall(t *testing.T) {
	const recipe = `FROM {{ .buildFrom }} AS build
ENV HOME={{ $home }}
RUN apk add --no-interactive --no-progress --no-cache git
RUN apt-get install {{ .package }} fake
FROM {{ .from }}
COPY --from=build /out /out
SHELL ["custom","-c"]
RUN apk add ignored
`
	result, err := (dockerfileParser{}).Analyze("Dockerfile.tmpl", []byte(recipe))
	if err != nil || result.Analysis.Extraction != ExtractionPartial || len(result.Dependencies) != 1 || result.Dependencies[0].Name != "git" {
		t.Fatal(result, err)
	}
	if _, err := (dockerfileParser{}).Analyze("Dockerfile", []byte(recipe)); err == nil {
		t.Fatal("unexpected template recovery for a plain Dockerfile")
	}
}

func TestScanDockerInstallOptions(t *testing.T) {
	result, err := Scan("../../testdata/docker-install-options", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	deps := sourceForPath(t, result, "Dockerfile").Dependencies
	if len(deps) != 3 {
		t.Fatal(deps)
	}
	for name, kind := range map[string]string{"jq": "deb", "git": "deb", "curl": "apk"} {
		d := dependencyByName(t, deps, name)
		if string(d.PackageType) != kind || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect || d.SourceGroup != "RUN" || d.Raw != name {
			t.Fatal(d)
		}
	}
}

func TestDockerPartialInstallPrefix(t *testing.T) {
	analyzer, _ := newDockerfileParser(dockerfileMatcherConfig{})
	got, err := analyzer.Analyze("Dockerfile", []byte("FROM scratch\nRUN apt-get update && apt-get install jq && echo ${bad.key} && apk add fake\n"))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "jq" || got.Analysis.Extraction != ExtractionPartial {
		t.Fatal(got, err)
	}
}

func TestScanDockerCompoundPins(t *testing.T) {
	root := t.TempDir()
	input := `FROM debian
RUN apt-get install "lib=${VERSION}-1~${DIST}" driver=2.*-1
RUN printf 'extra' | xargs apt install tool="${MAJOR}${PATCH}"
`
	if err := os.WriteFile(filepath.Join(root, "Dockerfile"), []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatalf("%v %+v", err, result)
	}
	for name, raw := range map[string]string{"lib": "lib=${VERSION}-1~${DIST}", "driver": "driver=2.*-1", "tool": "tool=${MAJOR}${PATCH}"} {
		d := dependencyByName(t, result.Sources[0].Dependencies, name)
		if d.Raw != raw || d.Version != "" || d.VersionConstraint != "" || d.PackageType != "deb" || d.SourceGroup != "RUN" {
			t.Fatalf("%+v", d)
		}
	}
}

func TestDockerERBRun(t *testing.T) {
	for _, tc := range []struct {
		script string
		want   []string
	}{
		{"apt install curl <% if dev? -%>extra <% end -%> git", []string{"curl", "git"}},
		{"apt install -t <% unless dev %>edge <% end %> maybe keep", []string{"keep"}},
		{"apt install <% if unknown() %> extra <% end %> git", nil},
		{"apt install <% if dev %>name<% end %>-suffix", nil},
		{"apt install <%= packages %>", nil},
	} {
		got, err := (dockerfileParser{}).Analyze("Dockerfile.template", []byte("FROM debian\nRUN "+tc.script+"\n"))
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, d := range got.Dependencies {
			if d.SourceGroup == "RUN" {
				names = append(names, d.Name)
			}
		}
		slices.Sort(names)
		if !slices.Equal(names, tc.want) {
			t.Errorf("%s: %v", tc.script, names)
		}
	}
}

func TestScanDockerERBRun(t *testing.T) {
	root := t.TempDir()
	input := "FROM debian\nRUN apt-get install git <% if dev? -%>extra <% end -%> build-essential\n"
	if err := os.WriteFile(filepath.Join(root, "Dockerfile.template"), []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatalf("%v %+v", err, result)
	}
	src := result.Sources[0]
	if src.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v", src.Analysis)
	}
	var names []string
	for _, d := range src.Dependencies {
		if d.SourceGroup == "RUN" {
			names = append(names, d.Name)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"build-essential", "git"}) {
		t.Fatalf("%v", names)
	}
}
