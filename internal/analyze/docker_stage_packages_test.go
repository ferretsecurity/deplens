package analyze

import "testing"

func TestDockerStagePackageGuards(t *testing.T) {
	const amd = "FROM debian AS base-amd64\nENV V 2.0\nENV TOOL tool=${V}\n"
	const arm = "FROM debian AS base-arm64\n"
	const pin = "ENV V 3.0\nENV TOOL tool=${V}\n"
	const final = "FROM base-${TARGETARCH}\n"
	const install = "apt-get install ${TOOL} codec=${VER}"
	for _, tc := range []struct {
		name, stages, setup, pre string
		want                     bool
	}{
		{"both", amd + arm + pin, "", "", true},
		{"missing", amd + arm, "", "", false},
		{"unknown version", amd + arm + "ENV TOOL tool=${V}\n", "", "", false},
		{"flag", amd + arm + "ENV TOOL --config-file\n", "", "", false},
		{"duplicate", amd + amd, "", "", false},
		{"shadowed", amd + arm + pin, "ENV TOOL --config-file\n", "", false},
		{"arg", amd + arm + pin, "ARG TOOL\n", "", false},
		{"multiple env", amd + arm + pin, "ENV X=a TOOL=-o\n", "", false},
		{"shell change", amd + arm + pin, "SHELL [\"bash\", \"-c\"]\n", "", false},
		{"reassigned", amd + arm + pin, "", "TOOL=-o; ", false},
		{"subshell", amd + arm + pin, "", "echo hi && ", false},
		{"overridden arch", "ARG TARGETARCH=other\n" + amd, "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := (dockerfileParser{}).Analyze("Dockerfile", []byte(tc.stages+final+tc.setup+"RUN "+tc.pre+install+"\n"))
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, d := range got.Dependencies {
				if d.Name == "codec" {
					found = true
				}
			}
			if found != tc.want {
				t.Fatal(got.Dependencies)
			}
		})
	}
}
