package analyze

import "testing"

func TestFVMFields(t *testing.T) {
	for _, tc := range []struct{ path, body, want string }{
		{".fvmrc", `{"flutter":"3.41.9"}`, "3.41.9"},
		{"app/.fvmrc", `{"flutter":"stable","flavors":{"test":"beta"}}`, "stable"},
		{"app/.fvm/fvm_config.json", `{"flutterSdkVersion":"beta"}`, "beta"},
		{"app/fvm_config.json", `{"flutterSdkVersion":"beta"}`, ""},
		{".fvm/fvm_config.json", `{"flutter":"stable"}`, ""},
		{".fvmrc", `{"flutterSdkVersion":"stable"}`, ""},
		{".fvmrc", `{"flavors":{"flutter":"dev"}}`, ""},
		{".fvmrc", `{"Flutter":"dev"}`, ""},
		{".fvmrc", `{"flutter":true}`, ""},
		{".fvmrc", `{"flutter":"$SDK"}`, ""},
	} {
		got, err := (fvmParser{}).Analyze(tc.path, []byte(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		if tc.want == "" {
			if got.Recognized || len(got.Dependencies) != 0 {
				t.Fatal(tc, got)
			}
		} else if len(got.Dependencies) != 1 || got.Dependencies[0].VersionConstraint != tc.want {
			t.Fatal(tc, got)
		}
	}
	if _, err := (fvmParser{}).Analyze(".fvmrc", []byte("{")); err == nil {
		t.Fatal("expected invalid JSON error")
	}
}

func TestFVMCustomRepository(t *testing.T) {
	for _, tc := range []struct {
		url, name string
		typ       PackageType
	}{
		{"https://github.com/acme/custom-flutter.git", "acme/custom-flutter", "github"},
		{"https://git.example.org/acme/flutter.git", "flutter", "generic"},
		{"", "flutter/flutter", "github"},
	} {
		got, err := (fvmParser{}).Analyze(".fvmrc", []byte(`{"flutter":"master","flutterUrl":"`+tc.url+`"}`))
		if err != nil || len(got.Dependencies) != 1 {
			t.Fatalf("%+v: %v", got, err)
		}
		d := got.Dependencies[0]
		if d.Name != tc.name || d.PackageType != tc.typ || d.VersionConstraint != "master" {
			t.Fatalf("%+v", d)
		}
		if tc.url != "" && (d.Attributes["source_url"] != tc.url || d.OriginKind != OriginGit) {
			t.Fatalf("%+v", d)
		}
	}
}
