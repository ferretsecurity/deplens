# JavaScript dependency extraction

The comparison used `deplens --json` on the same inputs with main at `87ec8dd3` and the JavaScript changes at `1733fd29`.
The links point to fixtures or Go tests for each case.
For example, scan `testdata/javascript/constraints` with both builds.
The first reports no dependencies and the second reports nine.

The last column shows historical gains in sources, references, and versions from the v310 experiment records.
Each experiment used its own baseline.
The comparison did not rerun that benchmark.

| Experiment | Fixture or test | Change in scanner output | Historical gains |
|------------|-----------------|--------------------------|------------------|
| 6 | [`constraints`](../../testdata/javascript/constraints/package.json) | Adds Node `>= 20`, `@demo/core` at `1.2.3`, and `bar` at `^4.0.0`. | 0/18536/319 |
| 9 | [`pnpm-overrides`](../../testdata/javascript/pnpm-overrides/pnpm-workspace.yaml) | Adds `@scope/lib` at `^3.0.0` for `parent@2>@scope/lib`. Files without overrides stay identified. | 0/5884/287 |
| 11 | [`TestJavaScriptCatalogScanResolvesUsedEntries`](../../internal/analyze/javascript_catalog_scan_test.go) | Adds the `pnpm@10.12.0` build requirement alongside React from the catalog. | 0/2122/988 |
| 27 | [`TestScanDevelopmentToolsWithoutInstallDeclarations`](../../internal/analyze/package_json_constraints_scan_test.go) | Adds Volta Node `22.14.0` and npm `>=10` from `devEngines`. | 0/146/95 |
| 28 | [`constraints`](../../testdata/javascript/constraints/package.json) | Adds Atom as a runtime host and Parcel `2.x` as a build tool. | 0/715/2 |
| 29 | [`TestScanEngineRedirectPreservesManagerPin`](../../internal/analyze/package_json_constraints_scan_test.go) | Skips `engines.npm = please-use-pnpm` and reports only `pnpm@10.0.1`. This prevents a false positive introduced by engine extraction. | 0/0/0 |
| 30 | [`yarn-patches`](../../testdata/javascript/yarn-patches/package.json) | Adds `@demo/core` at `1.2.3` and keeps `./patches/core.patch`. | 0/197/0 |
| 31 | [`local-replacements`](../../testdata/javascript/local-replacements/package.json) | Reports `portal:../widget` and `link:./shim` as local paths. | 0/270/0 |
| 32 | [`catalog-replacements`](../../testdata/javascript/catalog-replacements/package.json) | Resolves `widget` to `^2.1.0` and the named catalog alias to `@team/adapter` at `1.2.3`. | 0/113/0 |
| 33 | [`TestPackageJSONHostEngines`](../../internal/analyze/package_json_constraints_test.go) | Adds Git `>=2.11.0` as a build requirement and `bbPluginSdk` as a host. | 0/207/4 |
| 34 | [`TestManagerPinsPreserveRawIntegrity`](../../internal/analyze/package_json_constraints_test.go) | Adds `vlt@1.9.0` as a build requirement. | 0/22/2 |
| 35 | [`TestScanRegistryProtocolInManifestAndResolution`](../../internal/analyze/package_json_constraints_scan_test.go) | Keeps `react` as the name for `npm:^18.2.0`. The range used to become the name. | 0/5/0 |
| 36 | [`TestScanLegacyCorepackPin`](../../internal/analyze/package_json_constraints_scan_test.go) | Reports Yarn `1.22.22` and keeps the SHA-1 suffix in `raw`. | 0/0/9 |
| 37 | [`TestYarnPatchReplacement`](../../internal/analyze/package_json_constraints_test.go) | Reads `lib` at `1.2.3` through two nested patches. | 0/5/0 |
| 38 | [`TestJavaScriptCatalogScanWorkspaceOwnership`](../../internal/analyze/javascript_catalog_scan_test.go) | Resolves React to `^18.3.1` when a member sets only `nodeLinker`. The constraint was empty. | 0/8/0 |
| 39 | [`pnpm-overrides`](../../testdata/javascript/pnpm-overrides/pnpm-workspace.yaml) | Reads `@demo/widget@` as `@demo/widget` at `2.3.4`. | 0/5/1 |
| 40 | [`TestManagerPartialRequirements`](../../internal/analyze/package_json_constraints_test.go) | Reports `pnpm@9.12` without adding a patch number. | 0/15/0 |
| 41 | [`TestDevelopmentManagerIntegrity`](../../internal/analyze/package_json_constraints_test.go) | Reports Yarn `4.19.0` from `devEngines.packageManager` and keeps the SHA-256 suffix in `raw`. | 0/0/1 |
| 42 | [`TestScanAdditionalPackageManagers`](../../internal/analyze/package_json_constraints_scan_test.go) | Adds `nub@0.8.3` and `aube@1` as build requirements. | 0/3/2 |
| 43 | [`TestFirefoxEngineVersions`](../../internal/analyze/package_json_constraints_test.go) | Adds the Firefox runtime constraint `>=38.0a1`. | 0/2/0 |
| 44 | [`TestScanYarnWorkspaceResolutionPath`](../../internal/analyze/package_json_constraints_scan_test.go) | Reports `packages/@team/widget` as a workspace path. | 0/1/0 |
| 45 | [`TestEsyManifestResolution`](../../internal/analyze/package_json_constraints_test.go) | Adds the Git repository `team/pkg`, its commit, and `custom.json`. | 0/2/0 |
| 46 | [`TestManagerWithTruncatedBuildMetadata`](../../internal/analyze/package_json_constraints_test.go) | Reports pnpm for `pnpm@8.15.9+` with a diagnostic and no version. | 0/4/0 |
| 48 | [`TestYarnPatchAlias`](../../internal/analyze/package_json_constraints_test.go) | Reports `@team/lib` at `1.2.3` and keeps `local` as the declared name. | 0/1/0 |
| 215 | [`meteor`](../../testdata/meteor/package.js) | Adds a Meteor source with `chalk@5.3.0` and `@example/tools@2.0.0`. | 61/146/97 |
