# Java and other JVM languages

## Maven

The `java` analyzer reads `pom.xml` and published `*.pom` files. It inventories dependencies, managed dependencies, build plugins, managed plugins, and reporting plugins at the project and profile level. It also reads dependencies declared inside build and managed plugins, and project build extensions. Direct dependencies can take their version from matching project or profile dependency management. Directory scans include dependencies inherited from local parent POMs, record where each was declared, and apply local dependency management and inherited properties.

Maven `pom.xml` extraction includes root and profile `dependencies` and `dependencyManagement` sections. Profile source groups include the profile ID, such as `profiles.benchmark.dependencies`. Profile references carry `profile` and `conditional` attributes, plus activation XML when declared. deplens records every profile without deciding which profiles are active. Profile properties override root properties only within that profile. See [Maven profile references](#maven-profiles) for the attribute format.

POMs and their local parents also support Maven's built-in HTML 4 named entities, such as `&ndash;` and `&copy;`. Unknown entity references still produce a parse error.

## Gradle

Gradle Groovy and Kotlin builds retain literal `group:artifact` declarations, including dependencies whose versions come from a BOM. These references keep their configuration and scope, with no version or version constraint. deplens does not resolve BOM versions.

Rich `version { ... }` closures are not interpreted, including literal or dynamic `strictly`, `require`, `prefer`, and `reject` declarations. Known dependency coordinates remain in the result, and a warning marks extraction as partial. Strings inside these closures do not become dependency references.

Gradle build definitions preserve dependency constraints separately from direct declarations. References inside `dependencies { constraints { ... } }` have `relationship: "inconclusive"` and a `source_group` such as `constraints.implementation`. A constraint does not establish that the project uses the module. Scope comes from the original configuration, so `constraints.api` retains runtime scope. A matching direct declaration remains a separate reference.

Gradle build files resolve library uses such as `implementation(libs.google.android.material)` through the owning build's default `gradle/libs.versions.toml`. The build file reports the Maven reference with its configuration, scope, and requested version. Versionless entries stay versionless, including when the build imports a BOM. The catalog also reports the declaration. Missing or ambiguous aliases produce a `dependency-extraction-incomplete` warning.

Gradle version catalogs report each `[plugins]` alias as a build-scoped `generic` reference. The plugin ID is the name. A literal version or a shared `version.ref` supplies the requested constraint. The relationship is `inconclusive` because the catalog can contain unused aliases.

Gradle version catalogs retain rich version tables in `raw` and `attributes` and report partial extraction. Rich versions leave `version`, `version_constraint`, and `vers` unset because their semantics cannot be represented as one shared constraint. Version strings keep their existing constraint normalization.

deplens reads Maven names and exact versions from the component records in `gradle/verification-metadata.xml`. Each component contributes one reference across its artifacts and checksums. Trust rules apply only to verification configuration.

Gradle builds can have both a project lockfile (`gradle.lockfile`) and a buildscript lockfile (`buildscript-gradle.lockfile`). deplens extracts dependencies from both and lists each local lockfile on the build definition. It skips the `empty=` entry, which lists configurations with no locked dependencies.

## Maven profiles

Maven POM references use the following source groups. Profile declarations add
a `profiles.<id>.` prefix, for example `profiles.docs.reporting.plugins`.

| Source group | Relationship | Scope |
| --- | --- | --- |
| `dependencies` | `direct` | From the dependency declaration |
| `inherited.dependencies` | `direct` | From the parent dependency declaration |
| `dependencyManagement` | `inconclusive` | From the dependency declaration |
| `build.plugins` | `direct` | `build` |
| `build.pluginManagement` | `inconclusive` | `build` |
| `build.plugins.dependencies` | `direct` | `build` |
| `build.pluginManagement.dependencies` | `inconclusive` | `build` |
| `reporting.plugins` | `direct` | `build` |
| `build.extensions` (project only) | `direct` | `build` |

When a direct dependency omits its version, deplens looks for a matching
`dependencyManagement` entry. The key consists of group, artifact, type
(default `jar`), and classifier (default empty). A profile's own management
takes precedence over project management for dependencies in that profile.
The project takes precedence over its nearest local parent, then more distant
parents. Version expressions use the consuming project's or profile's properties.

When lookup succeeds, `version_constraint` and `vers` use the same normalization
as a declared version. The `raw` field keeps the versionless declaration.
`attributes.maven_managed_by` identifies the management entry's POM path
relative to the scan root and its source group, for example
`parent/pom.xml#dependencyManagement` or `pom.xml#profiles.docs.dependencyManagement`.
An explicit version takes precedence even if its expression cannot be resolved.
Imported BOMs remain declarations, and application dependency management applies
only to project and profile dependencies.

A dependency declared inside a build plugin carries the owning plugin's
`groupId:artifactId` in `attributes.maven_plugin`. Its normalized scope is
`build` even when the dependency declares a Maven scope such as `test`.

For plugins, an omitted `groupId` defaults to `org.apache.maven.plugins`.
A plugin without a declared version has no version constraint. deplens reports
managed plugin declarations separately, even when the same plugin appears in
`build.plugins`.

Profile references use these attributes:

| Attribute | Meaning |
| --- | --- |
| `profile` | Profile ID, with surrounding whitespace removed. |
| `conditional` | Always `"true"`. Profile activity is not evaluated. |
| `maven_activation` | Raw inner XML of the profile's `activation` element, with surrounding whitespace removed. Omitted when no activation element exists. |

Activation XML preserves declared conditions such as `activeByDefault`, JDK,
OS, property, and file requirements. deplens extracts every profile, including
profiles without activation declarations. The references do not assert that a
profile is active in any environment.

During a directory scan, Maven references can use properties from a local parent
POM. An omitted `parent.relativePath` defaults to `../pom.xml`. An empty
`<relativePath/>` disables lookup. An explicit path can name a POM file or a
directory containing `pom.xml`. The candidate must be inside the scan, outside
excluded directories, and match the declared parent group, artifact, and version.
Lookup skips symbolic links and follows up to 32 parent POMs. When both POMs
use the same version expression, such as `${graalvm.version}`, the child can
use the local parent's property value to match its version. A child override
that resolves to a different version prevents the match.

A child overrides properties from its parent chain. Each profile can override
properties for its own references. Parent profile properties are excluded.
Expressions in inherited values use the consuming project's coordinates and
property overrides. For example, `${project.artifactId}` names the child and
`${project.parent.artifactId}` names its declared parent. The `pom.*` aliases
work the same way. The unprefixed aliases `${parent.groupId}`,
`${parent.artifactId}`, and `${parent.version}` use the coordinates in the same
POM's `<parent>` element. An explicit property with the same name takes
precedence over an unprefixed alias.

An explicitly empty property contributes an empty string, including when
inherited or used to override a parent property. A version expression that
resolves to an empty string leaves the dependency without a version constraint.
The `raw` field keeps the original declaration. An unresolved coordinate or
version keeps its source expression and produces an extraction warning.

During a directory scan, each child also reports dependencies declared in its
local ancestors' project-level `dependencies`. The nearest declaration wins
for the same group, artifact, type, and classifier. Inherited references use
the child's properties and dependency management. Their
`attributes.maven_declared_in` gives the declaring POM's path relative to the
scan root. Parent profiles, plugins, and management entries stay in the
declaring POM's inventory.

If a declared parent is unavailable, the scan warns and keeps references from
the child and any validated parents. With known references the extraction is
partial. With no evidence of any declarations, dependency presence is unknown.

A profile without an ID uses its one-based position, such as
`profiles[2].dependencies` and `profile: "[2]"`. A dependency-bearing profile
without an ID produces a warning and incomplete extraction.

## Gradle version catalogs

Gradle version catalogs preserve rich version fields as `version_require`,
`version_strictly`, `version_prefer`, `version_reject`, and `version_reject_all`.
`version_reject` is a JSON string array encoded as a string, and
`version_reject_all` is the string `"true"` or `"false"`. Referenced versions
also retain `version_ref`. Rich versions leave `version`, `version_constraint`,
and `vers` unset and produce a partial-extraction warning. Their `raw` is
assembled TOML containing the alias declaration and its referenced version,
when present. It preserves unknown fields but does not retain comments or
original whitespace.
