import sbt._
import Keys._

object BuildPlugin extends AutoPlugin {
  override def requires = plugins.JvmPlugin
  override val projectSettings = Seq(
    scalaVersion := sys.props("toolchain.scala")
  )
}
