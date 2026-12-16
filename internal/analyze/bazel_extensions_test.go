package analyze

import "testing"

func TestBazelExtensionBindings(t *testing.T) {
	const bind = "c = use_extension('@rules_rust//crate_universe:extension.bzl', 'crate')\n"
	const call = "c.spec(package='log', version='0.4')\n"
	const pull = "p=use_repo_rule('@rules_img//img:pull.bzl','pull')\n"
	const image = "p(name='x',registry='example.org',repository='base',tag='v1')\n"
	for _, src := range []string{
		call + bind, bind + "c=other\n" + call, "use_extension=custom\n" + bind + call,
		"c=use_extension('other','crate')\n" + call, bind + "c.pull(image='example.org/base')",
		pull + "p.pull(image='example.org/base')", "use_repo_rule=other\n" + pull + image,
		pull + "p=other\n" + image, "p=use_extension('@rules_img//img:pull.bzl','pull')\n" + image,
	} {
		got, err := (bazelModuleParser{}).Analyze("MODULE.bazel", []byte(src))
		if err != nil || len(got.Dependencies) != 0 {
			t.Errorf("%s: %+v %v", src, got, err)
		}
	}
	for _, bad := range []string{
		"c.spec(package='foo',version=V)", "c.spec(package='foo',package='bar',version='1')",
		"c.spec(package='foo',git='https://example.org/foo',version='1')",
		"p(name='x',registry=R,repository='repo')", "p(registry='example.org',repository='repo',digest='bad')",
		"p(name='x',repository='repo',registries=LIST)",
	} {
		got, err := (bazelModuleParser{}).Analyze("MODULE.bazel", []byte(bind+pull+call+bad))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "log" || got.Analysis.Extraction != ExtractionPartial {
			t.Errorf("%s: %+v %v", bad, got, err)
		}
	}
}
