val unused = "org.example" % "unused" % "1.0"
lazy val used = "org.example" %% "used" % "2.0"
libraryDependencies ++= Seq(
  used,
  "org.example" % "direct" % "3.0"
)
