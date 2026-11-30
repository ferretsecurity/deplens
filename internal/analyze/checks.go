package analyze

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

type checkContext struct {
	root             string
	facts            evaluationContext
	sources          []DependencySourceResult
	codeownersInputs map[string]policyInput
}

type checkEvaluator struct {
	run          func(*checkContext, check) ([]CheckRun, []Finding)
	disabledRuns func(*checkContext, check, []DetectorID) []CheckRun
}

type compileCheckEvaluator func(evaluatorConfig) (checkEvaluator, error)

var javascriptLockfilePrerequisites = []DetectorID{"js", "js-pnpm-workspace", "js-npm-lock", "js-npm-shrinkwrap", "js-pnpm-lock", "js-yarn"}

var checkEvaluators = map[string]compileCheckEvaluator{
	"npm-lockfile-missing":  javascriptLockfileEvaluator("npm"),
	"pnpm-lockfile-missing": javascriptLockfileEvaluator("pnpm"),
	"yarn-lockfile-missing": javascriptLockfileEvaluator("yarn"),
	"javascript-conflicting-lockfiles": lockfileEvaluator(
		evaluateConflictingJavaScriptLockfiles,
		javascriptLockfilePrerequisites,
		javascriptCheckRoots,
	),
	"uv-lockfile-missing": lockfileEvaluator(
		evaluateUVLockfile,
		[]DetectorID{"python-pyproject", "python-uv"},
		func(ctx evaluationContext, add func(string)) {
			for root := range ctx.uv {
				add(root)
			}
		},
	),
	"cargo-application-lockfile-missing": lockfileEvaluator(
		evaluateCargoLockfile,
		[]DetectorID{"rust-cargo", "rust-cargo-lock"},
		func(ctx evaluationContext, add func(string)) {
			for _, manifest := range ctx.cargo {
				if manifest.detector == "rust-cargo" {
					add(manifest.root)
				}
			}
		},
	),
	"go-sum-missing": lockfileEvaluator(
		evaluateGoSum,
		[]DetectorID{"go-mod", "go-sum"},
		func(ctx evaluationContext, add func(string)) {
			for _, module := range ctx.goModules {
				add(module.root)
			}
		},
	),
	"composer-application-lockfile-missing": lockfileEvaluator(
		evaluateComposerLockfile,
		[]DetectorID{"php-composer", "php-composer-lock"},
		func(ctx evaluationContext, add func(string)) {
			for _, manifest := range ctx.composer {
				add(manifest.root)
			}
		},
	),
	"gemfile-application-lockfile-missing": lockfileEvaluator(
		evaluateGemfileLockfile,
		[]DetectorID{"ruby-gemfile", "ruby-gemfile-lock"},
		func(ctx evaluationContext, add func(string)) {
			for _, gemfile := range ctx.ruby {
				add(gemfile.root)
			}
		},
	),
	"dependency-source-codeowners": compileCodeownersEvaluator,
}

func javascriptLockfileEvaluator(manager string) compileCheckEvaluator {
	return lockfileEvaluator(
		func(ctx evaluationContext, configured check) ([]CheckRun, []Finding) {
			return evaluateJavaScriptLockfile(ctx, configured, manager)
		},
		append(slices.Clone(javascriptLockfilePrerequisites), "js-yarnrc"),
		javascriptCheckRoots,
	)
}

func javascriptCheckRoots(ctx evaluationContext, add func(string)) {
	for root := range ctx.javascript.manifests {
		add(root)
	}
	for root := range ctx.javascript.pnpm {
		add(root)
	}
	for root := range ctx.javascript.yarn {
		add(root)
	}
}

func lockfileEvaluator(
	run func(evaluationContext, check) ([]CheckRun, []Finding),
	prerequisites []DetectorID,
	projectRoots func(evaluationContext, func(string)),
) compileCheckEvaluator {
	return func(config evaluatorConfig) (checkEvaluator, error) {
		if len(config.config.Content) != 0 {
			return checkEvaluator{}, fmt.Errorf("%s configuration: unknown fields are not supported", config.Type)
		}
		return checkEvaluator{
			run: func(ctx *checkContext, configured check) ([]CheckRun, []Finding) {
				return run(ctx.facts, configured)
			},
			disabledRuns: func(ctx *checkContext, configured check, disabled []DetectorID) []CheckRun {
				var removed []DetectorID
				for _, id := range disabled {
					if slices.Contains(prerequisites, id) {
						removed = append(removed, id)
					}
				}
				if len(removed) == 0 {
					return nil
				}
				subjects := make(map[FindingSubject]struct{})
				projectRoots(ctx.facts, func(root string) { subjects[projectSubject(root)] = struct{}{} })
				for _, parseError := range ctx.facts.parseErrors {
					if slices.Contains(prerequisites, parseError.detector) {
						subjects[projectSubject(path.Dir(parseError.path))] = struct{}{}
					}
				}
				return disabledCheckRuns(configured.ID, removed, subjects)
			},
		}, nil
	}
}

func disabledCheckRuns(id CheckID, removed []DetectorID, subjects map[FindingSubject]struct{}) []CheckRun {
	names := make([]string, 0, len(removed))
	for _, detector := range removed {
		names = append(names, string(detector))
	}
	slices.Sort(names)
	detail := "prerequisite detectors disabled: " + strings.Join(names, ", ")
	if len(subjects) == 0 {
		return []CheckRun{skippedRun(id, projectSubject(""), "detector-disabled", detail)}
	}
	runs := make([]CheckRun, 0, len(subjects))
	for subject := range subjects {
		runs = append(runs, skippedRun(id, subject, "detector-disabled", detail))
	}
	return runs
}

func evaluateChecks(root string, facts evaluationContext, sources []DependencySourceResult, checks []check, disabled []DetectorID) ([]CheckRun, []Finding) {
	ctx := checkContext{root: root, facts: facts, sources: sources}
	runs := make([]CheckRun, 0)
	findings := make([]Finding, 0)
	for _, configured := range checks {
		if skipped := configured.evaluator.disabledRuns(&ctx, configured, disabled); len(skipped) > 0 {
			runs = append(runs, skipped...)
			continue
		}
		checkRuns, checkFindings := configured.evaluator.run(&ctx, configured)
		runs = append(runs, checkRuns...)
		findings = append(findings, checkFindings...)
	}
	slices.SortFunc(runs, compareCheckRun)
	slices.SortFunc(findings, compareFinding)
	return runs, findings
}
