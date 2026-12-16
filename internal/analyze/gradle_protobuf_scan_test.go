package analyze

import "testing"

func TestScanGradleProtobuf(t *testing.T) {
	result, err := Scan("../../testdata/java/gradle-protobuf", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "tools.gradle.kts")
	if s.Detector != "java-gradle-script" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	compiler := dependencyByName(t, s.Dependencies, "com.google.protobuf:protoc")
	if compiler.SourceGroup != "protobuf.protoc" || compiler.PackageType != "maven" || compiler.Scope != ScopeBuild || compiler.VERS != "vers:maven/3.25.3" {
		t.Fatal(compiler)
	}
	plugin := dependencyByName(t, s.Dependencies, "io.grpc:protoc-gen-grpc-kotlin")
	if plugin.SourceGroup != "protobuf.plugins.grpckt" || plugin.Relationship != RelationshipDirect || plugin.VersionConstraint != "[1.4.1]" || plugin.Attributes["classifier"] != "jdk8" || plugin.Attributes["extension"] != "jar" {
		t.Fatal(plugin)
	}
}
