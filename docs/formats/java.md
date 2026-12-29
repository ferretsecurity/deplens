# Java and other JVM languages

deplens reads these files for Java, Kotlin, Scala, and Clojure projects.
For the fields of each dependency, see [Dependency reference](../dependency-reference.md).

| File | Detector | What deplens reports |
|------|----------|----------------------|
| `pom.xml`, `*.pom.xml`, and published `*.pom` files | `java` | Dependencies, managed dependencies, plugins, and extensions. See [Maven POM sections](#maven-pom-sections). |
| `.mvn/extensions.xml` | `java-maven-extensions` | Each core extension as a direct build dependency in `extensions`. |
| `build.gradle` and `build.gradle.kts` | `java-gradle` and `java-gradle-kts` | Each dependency declaration. See [Gradle build files](#gradle-build-files). |
| `*.versions.toml` | `java-gradle-version-catalog` | Each library and plugin alias. See [Gradle version catalogs](#gradle-version-catalogs). |
| `gradle.lockfile` and `buildscript-gradle.lockfile` | `java-gradle-lockfile` | Each locked module, with its version. See [Gradle lockfiles and verification metadata](#gradle-lockfiles-and-verification-metadata). |
| `gradle/verification-metadata.xml` | `java-gradle-verification-metadata` | Each component, with its version. |
| `settings.gradle` and `settings.gradle.kts` | `java-gradle-settings` and `java-gradle-settings-kts` | The file only, as `identified only`. |
| `gradle/wrapper/gradle-wrapper.properties` | `java-gradle-wrapper` | The Gradle version from a literal HTTP or HTTPS `distributionUrl` ending in `gradle-<version>-bin.zip` or `gradle-<version>-all.zip`. |
| `.scalafmt.conf` | `scalafmt` | `scalameta/scalafmt` as a build dependency for a single top-level `version` such as `3.8.6`. |
| `build.sbt` | `scala-sbt-build` | Direct coordinates and module values referenced by `libraryDependencies`, including `%%` and `%%%` cross-built ones. A version can be a string or the name of a top-level `val` or `lazy val` with a literal string value. Both `% Test` and `% "test"` set the test scope. |
| `project/plugins.sbt` | `scala-sbt-plugins` | Explicit `addSbtPlugin` calls with build scope. If the version is dynamic, deplens keeps the plugin name and reports a warning. |
| `project/Dependencies.scala` and `project/build.properties` | `scala-sbt-dependencies` and `scala-sbt-build-props` | The file only, as `identified only`. |
| `build.sc` | `scala-mill` | Each dependency, including `import $ivy` build plugins. |
| `build.mill.yaml` | `scala-mill` | Literal Maven coordinates in `mvnDeps` lists. |
| `ivy.xml` | `java-ivy` | Each dependency. |
| `ivysettings.xml` | `java-ivy-settings` | The file only, as `identified only`. |
| Ant `build.xml` | `java-ant-build` | [Maven task dependencies](../dependency-reference.md#maven-tasks-in-ant-builds). Other builds appear as `identified only`. |
| `bb.edn` | `clojure-deps-edn` | Babashka dependencies from `:deps` and each task's `:extra-deps`. |
| `deps.edn`, `project.clj`, and `build.boot` | `clojure-deps-edn`, `clojure-project-clj`, and `clojure-boot` | Each dependency, with a scope from its alias or profile. |

For sbt, the CLI shows `group:artifact:version` or `group:artifact` when deplens cannot resolve the version.
The JSON `raw` field keeps the sbt operator (`%`, `%%`, or `%%%`).

For Clojure, deplens reads dependency maps and profiles with metadata.
In `deps.edn`, the `:override-deps` and `:default-deps` maps in an alias can change a dependency without adding it to the project.
deplens reports these entries with the alias scope and `relationship: "inconclusive"`.
It skips regular expression literals and forms that start with `#_`.

`identified only` means that deplens reports the file without extracting dependencies.

## Maven POM sections

deplens reads these sections of a POM, at the project level and in each profile:

| `source_group` | `relationship` | `scope` |
|----------------|----------------|---------|
| `dependencies` | `direct` | From the dependency declaration |
| `parent`, project level only | `direct` | `build` |
| `inherited.dependencies` | `direct` | From the parent declaration. See [Maven parent POMs](#maven-parent-poms). |
| `dependencyManagement` | `inconclusive` | From the dependency declaration |
| `build.plugins` | `direct` | `build` |
| `build.pluginManagement` | `inconclusive` | `build` |
| `build.plugins.dependencies` | `direct` | `build` |
| `build.pluginManagement.dependencies` | `inconclusive` | `build` |
| `reporting.plugins` | `direct` | `build` |
| `build.extensions`, project level only | `direct` | `build` |

`version_constraint` writes a plain version as an exact range, such as `[5.11.0]`, and keeps a range as written, such as `[2.0,3.0)`.

A dependency of a build plugin has the plugin's `groupId:artifactId` in `attributes.maven_plugin`. Its `scope` is `build`, even when it declares a Maven scope such as `test`.
A plugin without a `groupId` gets `org.apache.maven.plugins`. A plugin without a version has no `version_constraint`.
deplens reports a plugin in `build.pluginManagement` separately, even when the same plugin is in `build.plugins`.

deplens reads these inputs from build plugin configurations and their executions.
Each input has `build` scope and the plugin's `relationship`.
The `attributes.maven_plugin` field names the plugin.
deplens appends the suffix to the plugin's `source_group`.

| Plugin | Input | Suffix |
|--------|-------|--------|
| Maven Compiler | Annotation processors | `.annotationProcessorPaths` |
| Maven Dependency | Artifacts to copy or unpack | `.artifactItems` |
| Animal Sniffer | Signature artifact | `.signature` |
| Maven Site | Report plugins | `.reportPlugins` |
| Maven Javadoc | Doclets and extra dependencies | `.docletArtifacts` and `.additionalDependencies` |
| Go Offline | Dynamic dependencies | `.dynamicDependencies` |
| ModiTect | Module artifacts | `.modules` |
| Protobuf (`org.xolstice.maven.plugins`) | Compiler plugins | `.protocPlugins` |
| Protobuf (`io.github.ascopes`) | Binary plugins | `.binaryMavenPlugins` |
| Spring Boot | Builder image, run image, and external buildpacks | `.image.builder`, `.image.runImage`, and `.image.buildpacks` |

deplens also reads Javadoc inputs in reporting plugins and report sets.

Spring Boot images use `package_type: docker`.
For buildpacks, deplens recognizes images with a `docker://` prefix, a tag, or a digest.
It skips builder selections such as `urn:cnb:builder:example/java` and `example/java@1.2.3`.
Local paths and ambiguous names such as `example/java` produce a warning and `partial` extraction.
Use `docker://` to distinguish an untagged image from a buildpack ID.

An unresolved version or coordinate keeps its expression, such as `${revision}`, and gives an extraction warning.
deplens reads UTF-8 POMs and those that declare `ISO-8859-1` in the XML header.
POMs can use the HTML 4 named entities that Maven accepts, such as `&ndash;` and `&copy;`. An unknown entity is a parse error.

## Maven managed versions

When a direct dependency has no version, deplens looks for a matching `dependencyManagement` entry.
An entry matches on group, artifact, type, and classifier. The type defaults to `jar`, and the classifier to empty.

deplens looks in this order:

1. The profile's own `dependencyManagement`, for a dependency in that profile.
1. The project's `dependencyManagement`.
1. The nearest local parent POM, then more distant parents.

When it finds a match, `version_constraint` and `vers` come from the managed version, and `raw` keeps the declaration without a version.
`attributes.maven_managed_by` names the POM, relative to the scan root, and the section, for example `parent/pom.xml#dependencyManagement` or `pom.xml#profiles.docs.dependencyManagement`.
Version expressions use the properties of the project or profile that uses the dependency.

An explicit version wins, even when deplens cannot resolve it.
An imported BOM stays a declaration: deplens does not read the versions in it.
Maven Compiler annotation processors without a version use the same `dependencyManagement` lookup.
For a Maven Dependency Plugin artifact item without a version, deplens first checks matching project dependencies, then `dependencyManagement`.
If neither section has an exact match, deplens checks both again in the same order using only group and artifact.
The first matching declaration supplies the version.
For example, `attributes.maven_managed_by` can point to `pom.xml#dependencies` when a project dependency supplies the version.

## Maven profiles

deplens reports every profile, and does not decide which profiles are active.
A profile entry has the profile ID in its `source_group`, such as `profiles.benchmark.dependencies` or `profiles.docs.reporting.plugins`, and these attributes:

| Attribute | Value |
|-----------|-------|
| `profile` | The profile ID, without surrounding spaces. |
| `conditional` | Always `"true"`. |
| `maven_activation` | The inner XML of the profile's `activation` element, such as an `activeByDefault`, JDK, OS, property, or file condition. Omitted when the profile has no `activation`. |

A profile's properties override the project properties only for that profile's entries.
A profile without an ID is named by its position, starting at 1, such as `profiles[2].dependencies` and `profile: "[2]"`. When it has dependencies, deplens adds a warning and reports `partial`.

## Maven parent POMs

deplens reports the declared parent even when it cannot read the parent POM.
In a directory scan, deplens finds the local parent POM of each POM:

- Without `relativePath`, it looks at `../pom.xml`. An empty `<relativePath/>` turns the lookup off.
- `relativePath` can name a POM file or a directory with a `pom.xml`.
- The parent must be in the scan, outside excluded directories, and match the declared group, artifact, and version.
- When both POMs use the same version expression, such as `${graalvm.version}`, the child can use the parent's value of it to match. A child value that resolves to a different version prevents the match.
- deplens skips symbolic links, and follows up to 32 parents.

Properties:

- A child overrides properties from its parents. Parent profile properties do not apply.
- `${project.artifactId}` names the child, and `${project.parent.artifactId}` its parent. The `pom.*` forms work the same way.
- `${parent.groupId}`, `${parent.artifactId}`, and `${parent.version}` use the `<parent>` element of the same POM. A property with the same name wins.
- An empty property gives an empty string, also when inherited or overriding. A version that resolves to empty leaves no `version_constraint`.

Each child also reports the project-level `dependencies` of its local parents, with `source_group: "inherited.dependencies"` and `attributes.maven_declared_in` set to the declaring POM.
The nearest declaration wins for the same group, artifact, type, and classifier, and uses the child's properties and managed versions.
Parent profiles, plugins, and `dependencyManagement` entries stay with the parent.

When a parent is missing, deplens warns and keeps the references it found, and reports `partial`. With no references, it reports `unknown`.

## Gradle build files

deplens reads literal `group:artifact` declarations in Groovy and Kotlin build files, with their configuration in `source_group` and a matching `scope`.

- For dynamic selectors such as `latest.release` and `1.7.+`, deplens keeps the selector in `version_constraint` and omits `vers`. The same rule applies to Ivy revisions.
- For `implementation("org.example:lib:$libVersion")`, deplens keeps `org.example:lib` and the raw declaration, leaves the version unset, and reports `partial`.
- In `build.gradle`, deplens reads literal entries in Groovy maps such as `ext.deps = [api: 'org.sample:client:2.1']`. Each entry has `relationship: "inconclusive"` because the build can leave it unused.
- A dependency whose version comes from a BOM has no version. deplens does not read BOM versions.
- deplens does not read rich `version { ... }` blocks, such as `strictly`, `require`, `prefer`, and `reject`. It keeps the coordinates, adds a warning, and reports `partial`.
- Entries in `dependencies { constraints { ... } }` have `relationship: "inconclusive"` and a `source_group` such as `constraints.implementation`. A constraint does not mean the project uses the module. The scope comes from the configuration, so `constraints.api` has `runtime`. A direct declaration of the same module stays a separate entry.
- A catalog alias, such as `implementation(libs.google.android.material)`, resolves through the build's `gradle/libs.versions.toml`, with the configuration, scope, and version. An entry without a version stays without one. A missing or ambiguous alias gives a `dependency-extraction-incomplete` warning.

## Gradle version catalogs

deplens scans named catalogs such as `gradle/build.versions.toml` and `tools/deps.versions.toml`.
Outside `gradle/`, deplens requires a recognizable library module or plugin entry.
Only `gradle/libs.versions.toml` supplies aliases for `libs` in build files.

Each `[libraries]` alias is one dependency with `relationship: "inconclusive"`, because a catalog can hold unused aliases.
Each `[plugins]` alias is a `generic` dependency with `scope: "build"`, the plugin ID as `name`, and its literal or `version.ref` version as `version_constraint`.

A rich version table leaves `version`, `version_constraint`, and `vers` unset, and the source shows `partial`.
Its fields go in attributes: `version_require`, `version_strictly`, `version_prefer`, `version_reject`, `version_reject_all`, and `version_ref`.
`version_reject` is a JSON array written as a string, and `version_reject_all` is `"true"` or `"false"`.
`raw` holds TOML that deplens builds from the alias and its referenced version. It keeps unknown fields, but not comments or spacing.

## Gradle lockfiles and verification metadata

deplens reads both `gradle.lockfile` and `buildscript-gradle.lockfile`, and lists both in the `lockfiles` field of the build file.
Each entry has its version, and its configurations in `attributes.configurations`. deplens skips the `empty=` line.

In `gradle/verification-metadata.xml`, each component is one dependency with its name and exact version, across all its artifacts and checksums. Trust rules are not dependencies.

## Related topics

- [Dependency reference](../dependency-reference.md), for the fields of each dependency
- [Dependency coverage](../dependency-coverage.md), for every built-in detector
