package analyze

import "testing"

func TestGradleProtobufTools(t *testing.T) {
	const script = `subprojects {
 if (file("src").exists()) {
  protobuf {
   protoc {
    if (os == "osx") { artifact = 'org:compiler:2:osx' }
    else { artifact = 'org:compiler:2' }
   }
   plugins {
    grpc { artifact = "org:generator:${grpcVersion}" }
   }
  }
 }
}`
	got, err := (gradleBuildParser{}).Analyze("build.gradle", []byte(script))
	if err != nil || len(got.Dependencies) != 3 || got.Analysis.Extraction != ExtractionPartial {
		t.Fatal(got, err)
	}
	d := dependencyByName(t, got.Dependencies, "org:generator")
	if d.SourceGroup != "protobuf.plugins.grpc" || d.VersionConstraint != "" || d.Raw != "org:generator:${grpcVersion}" {
		t.Fatal(d)
	}
}

func TestGradleProtobufScope(t *testing.T) {
	const script = `protoc { artifact = "wrong:outside:1" }
tasks { protobuf { protoc { artifact = "wrong:task:1" } } }
protobuf {
 artifact = "wrong:outer:1"
 generateProtoTasks { plugins { grpc { artifact = "wrong:task:1" } } }
 plugins {
  artifact = "wrong:container:1"
  id("grpc") {
   artifact = "org:generator:1"
   artifact = "org:generator:1"
   metadata { artifact = "wrong:metadata:1" }
  }
 }
 protoc {
  // artifact = "wrong:comment:1"
  artifact = "wrong:dynamic:" + version
  artifact = "$group:wrong:1"
  artifact = 'wrong:kotlin:1'
 }
}`
	got, err := (gradleBuildParser{}).Analyze("build.gradle.kts", []byte(script))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "org:generator" {
		t.Fatal(got, err)
	}
}
