package analyze

import (
	"slices"
	"testing"
)

func TestSetupScopedLists(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		name, code string
		want       []string
	}{
		{"constant in invoked function", `deps=["base>=1"]
def package():
    setup(install_requires=deps)
if __name__ == "__main__":
    package()`, []string{"base>=1"}},
		{"fresh suffix after removal", `import copy
deps=["old"]
def package():
    local=copy.deepcopy(deps)
    local.remove("old")
    local+=["new==1"]
    opts=dict(extras_require={"full":local})
    setup(**opts)
if __name__=="__main__":
    package()`, []string{"new==1"}},
		{"shared extras", `dev=["one"]
opts={"lint":dev,"test":dev}
setup(extras_require=opts)`, []string{"one"}},
		{"marker", `marker=("python_version >= '3.10' " "and sys_platform == 'linux'")
tools=["tool==2; %s" % marker]
setup(extras_require={"dev":tools,"all":tools})`, []string{"tool==2; python_version >= '3.10' and sys_platform == 'linux'"}},
		{"possible windows addition", `import sys
deps=["core"]
if sys.platform.startswith("win"):
    deps+=["win"]
try:
    setup(install_requires=deps)
finally:
    cleanup()`, []string{"core", "win"}},
		{"alternative installation", `import os
deps=[]
extra={}
defaults=["full"]
if os.getenv("MINIMAL"):
    extra["default"]=defaults
else:
    deps+=defaults
setup(install_requires=deps,extras_require=extra)`, []string{"full"}},
		{"platform selector", `def requirements():
    platform=detect()
    if platform in ["cpu","gpu"]:
        return ["one"]
    elif platform=="other":
        return ["two"]
setup(install_requires=requirements())`, []string{"one", "two"}},
		{"named return lists", `def extras():
    unused=["ghost"]
    dev=["test"]
    docs=["guide"]
    return {"docs":docs,"dev":dev}
setup(extras_require=extras())`, []string{"guide", "test"}},
		{"mutated after capture", `tools=["ghost"]
extra={"x":tools,"y":tools}
tools.clear()
setup(extras_require=extra)`, nil},
		{"rebound after capture", `tools=[]
extra={"x":tools,"y":tools}
tools=["ghost"]
setup(extras_require=extra)`, nil},
		{"unknown call", `tools=["ghost"]
mutate(tools)
setup(extras_require={"x":tools,"y":tools})`, nil},
		{"shadowed global", `deps=["ghost"]
def package():
    deps=load()
    setup(install_requires=deps)
if __name__=="__main__":
    package()`, nil},
		{"not invoked", `deps=["ghost"]
def package():
    setup(install_requires=deps)
if __name__=="__main__":
    different()`, nil},
		{"duplicate branch", `def requirements():
    platform=detect()
    if platform=="cpu":
        return []
    elif platform=="cpu":
        return ["ghost"]
setup(install_requires=requirements())`, nil},
		{"unreachable branch", `def requirements():
    platform="cpu"
    if platform=="gpu":
        return ["ghost"]
setup(install_requires=requirements())`, nil},
		{"mutated return list", `def extras():
    dev=["ghost"]
    dev.clear()
    return {"dev":dev}
setup(extras_require=extras())`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, root+"/setup.py", "from setuptools import setup\n"+tc.code+"\n")
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, s := range result.Sources {
				got = append(got, dependencyNames(s.Dependencies)...)
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}
