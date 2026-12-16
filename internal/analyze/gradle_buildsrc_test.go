package analyze

import "testing"

func TestGradleBuildSrcConstants(t *testing.T) {
	const text = `object Versions {
 const val lib = "2.3"
}
object Deps {
 const val version = "1"
 object Nested {
   val version = dynamic()
   const val lib = "org:lib:${Versions.lib}@aar"
   const val unresolved = "org:other:$version"
   const val unused = "org:unused:1"
   // const val commented = "org:commented:1"
   private const val hidden = "org:hidden:1"
   const val duplicate = "org:duplicate:1"
   const val duplicate = "org:duplicate:2"
 }
}`
	used := map[buildSrcUse]bool{}
	for _, name := range []string{"lib", "unresolved", "commented", "hidden", "duplicate"} {
		used[buildSrcUse{key: "Deps.Nested." + name}] = true
	}
	deps := map[string][]DependencyReference{}
	parseKotlinCatalog("Deps.kt", text).resolve(used, deps)
	got := deps["Deps.kt"]
	if len(got) != 2 || got[0].Name != "org:lib" || got[0].VersionConstraint != "[2.3]" || got[0].Attributes["extension"] != "aar" || got[1].Name != "org:other" || got[1].VersionConstraint != "" {
		t.Fatalf("constants = %+v", got)
	}
}
