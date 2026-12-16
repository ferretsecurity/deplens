libraryDependencies ++= Seq(
  "sample" %% "client" % Versions.client,
  "sample" % "checks" % checksVersion.value % Test
)
