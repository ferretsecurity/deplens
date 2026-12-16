lazy val httpVersion = "1.7.0"
libraryDependencies ++= Seq(
  "example" %% "client" % httpVersion,
  "example" %% "client-tests" % httpVersion % Test
)
