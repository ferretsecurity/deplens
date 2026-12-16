package analyze

import "testing"

func TestGradleLocalPluginVersions(t *testing.T) {
	for _, tc := range []struct {
		script string
		kotlin bool
		want   string
	}{
		{`plugins { def v = '1.2-rc1'; id 'example' version v }`, false, "example:1.2-rc1"},
		{`plugins { run { val v = "2.0"; kotlin("jvm").version(v).apply(false) }; id("other") version v }`, true, "org.jetbrains.kotlin.jvm:2.0"},
		{`plugins { val v = "1"; id("x") version v; id("x") version "1" }`, true, "x:1"},
		{`plugins { def v="2"; v="3"; id "x" version v }`, false, ""},
		{`plugins { val v="1"; val v="2"; id("x") version v }`, true, ""},
		{`plugins { id("x") version v; val v="1" }`, true, ""},
		{`plugins { val v="1"; other { id("x") version v } }`, true, ""},
		{`plugins { val v="1"; id("x") version v + suffix }`, true, ""},
	} {
		path := "build.gradle"
		if tc.kotlin {
			path += ".kts"
		}
		text, code, err := jvmBuildLexicalContent(path, tc.script, "Gradle build")
		if err != nil {
			t.Fatal(err)
		}
		got := gradlePlugins(text, code, path)
		if tc.want == "" && len(got) != 0 || tc.want != "" && (len(got) != 1 || got[0].Raw != tc.want) {
			t.Errorf("%s got %+v", tc.script, got)
		}
	}
}

func TestGradleUnresolvedPluginScope(t *testing.T) {
	for _, tc := range []struct{ file, script string }{
		{"settings.gradle", `plugins { id "example" version "$v" }`},
		{"build.gradle", `pluginManagement { plugins { id "example" version "$v" } }`},
		{"settings.gradle", `pluginManagement { plugins { id "example" version '$v' } }`},
		{"settings.gradle", `pluginManagement { plugins { id "example" version "${compute()}" } }`},
		{"settings.gradle", `pluginManagement { plugins { id "$prefix.example" version "$v" } }`},
		{"settings.gradle", `pluginManagement { other { plugins { id "example" version "$v" } } }`},
		{"settings.gradle.kts", `plugins { kotlin("jvm") version "{{a+b}}" }`},
		{"build.gradle.kts", `plugins { kotlin("jvm") version "{{v}}" + suffix }`},
		{"build.gradle.kts", `plugins { kotlin("$target") version "{{v}}" }`},
		{"build.gradle.kts", `plugins { kotlin("jvm") version "{{v}}-snapshot" }`},
	} {
		text, code, err := jvmBuildLexicalContent(tc.file, tc.script, "Gradle build")
		if err != nil {
			t.Fatal(err)
		}
		if got := gradlePlugins(text, code, tc.file); len(got) != 0 {
			t.Errorf("%s: %+v", tc.script, got)
		}
	}
}
