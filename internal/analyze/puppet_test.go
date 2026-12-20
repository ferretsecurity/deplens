package analyze

import "testing"

func TestPuppetStaticForgeOnly(t *testing.T) {
	got, err := (puppetParser{}).Analyze("Puppetfile", []byte(`
# mod 'wrong/comment'
=begin
mod 'wrong/block'
=end
mod 'wrong/git', :git => 'https://example.org/repo.git'
mod 'wrong/dynamic', version
mod "example/ok", "2.3.0-rc1" # pin
`))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "example/ok" || got.Dependencies[0].VersionConstraint != "2.3.0-rc1" {
		t.Fatalf("%+v %v", got, err)
	}
}
