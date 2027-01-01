package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/ferretsecurity/deplens/internal/analyze"
	"github.com/ferretsecurity/deplens/internal/render"
)

var defaultIgnoreDirs = []string{
	".git",
	"node_modules",
	".venv",
	"venv",
	"vendor",
	".tox",
	".mypy_cache",
	".pytest_cache",
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	cfg, usage, err := parseArgs(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			if _, writeErr := stdout.Write([]byte(usage)); writeErr != nil {
				fmt.Fprintf(stderr, "error: writing output: %v\n", writeErr)
				return 1
			}
			return 0
		}
		fmt.Fprintf(stderr, "error: %v\n", err)
		if usage != "" {
			fmt.Fprintln(stderr)
			if _, writeErr := stderr.Write([]byte(usage)); writeErr != nil {
				fmt.Fprintf(stderr, "error: writing output: %v\n", writeErr)
				return 1
			}
		}
		return 1
	}
	if cfg.version {
		if _, err := fmt.Fprintf(stdout, "deplens %s\n", buildVersion()); err != nil {
			fmt.Fprintf(stderr, "error: writing output: %v\n", err)
			return 1
		}
		return 0
	}

	ruleset, err := analyze.ComposeRules(cfg.rulesPath, cfg.extendRulesPaths)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	ruleset, err = ruleset.Exclude(cfg.disableRules, cfg.disableChecks, cfg.excludePresets...)
	if err != nil {
		base := cfg.rulesPath
		if base == "" {
			base = "built-in rules"
		}
		origins := append([]string{base}, cfg.extendRulesPaths...)
		fmt.Fprintf(stderr, "error: %v (rules from %s)\n", err, strings.Join(origins, ", "))
		return 1
	}

	result, err := analyze.Scan(cfg.path, cfg.ignoreDirs, ruleset)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	exitCode := 0
	if cfg.generate != "" {
		if err := analyze.Generate(&result, analyze.GenerationFormat(cfg.generate), cfg.overwriteGenerated); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			exitCode = 1
		}
	}

	var output []byte
	if cfg.json {
		output, err = render.JSON(result)
	} else {
		output = []byte(render.Human(result, render.HumanOptions{
			ShowWithoutDependencies: cfg.showWithoutDependencies,
		}))
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	if _, err := stdout.Write(output); err != nil {
		fmt.Fprintf(stderr, "error: writing output: %v\n", err)
		return 1
	}
	if len(output) == 0 || output[len(output)-1] != '\n' {
		fmt.Fprintln(stdout)
	}

	return exitCode
}

// buildVersion returns the module version that Go derives from the Git tag at build time.
func buildVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

type config struct {
	excludePresets          []string
	disableRules            []string
	disableChecks           []string
	path                    string
	json                    bool
	showWithoutDependencies bool
	ignoreDirs              []string
	rulesPath               string
	extendRulesPaths        []string
	generate                string
	overwriteGenerated      bool
	version                 bool
}

func parseArgs(args []string) (config, string, error) {
	cfg := config{
		path:       ".",
		ignoreDirs: append([]string(nil), defaultIgnoreDirs...),
	}

	fs := flag.NewFlagSet("deplens", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {
	}
	renderUsage := func() string {
		var usage strings.Builder
		fmt.Fprintln(&usage, "Usage: deplens [flags] [path]")
		fmt.Fprintln(&usage)
		fmt.Fprintln(&usage, "Scan a directory tree and report dependency sources.")
		fmt.Fprintln(&usage)
		fmt.Fprintln(&usage, "Flags:")
		fs.SetOutput(&usage)
		fs.PrintDefaults()
		fs.SetOutput(io.Discard)
		return usage.String()
	}
	fs.BoolVar(&cfg.json, "json", false, "emit machine-readable JSON output")
	fs.BoolVar(&cfg.showWithoutDependencies, "show-without-dependencies", false, "include dependency sources confirmed to have no dependency references")
	fs.StringVar(&cfg.generate, "generate", "", "generate dependency files (supported: python-requirements, maven-pom)")
	fs.BoolVar(&cfg.overwriteGenerated, "overwrite-generated", false, "replace existing generated files after preflight succeeds")
	fs.BoolVar(&cfg.version, "version", false, "print the deplens version")

	var ignore string
	fs.StringVar(&ignore, "ignore", "", "comma-separated directory names to skip")
	fs.StringVar(&cfg.rulesPath, "rules", "", "path to a YAML file replacing built-in detectors and checks")
	fs.Func("extend-rules", "append detectors and checks from a YAML file (repeatable)", func(path string) error {
		cfg.extendRulesPaths = append(cfg.extendRulesPaths, path)
		return nil
	})

	fs.Func("exclude-preset", "exclude covered detectors: snyk, socket, syft, or trivy (exact name, repeatable)", func(name string) error {
		cfg.excludePresets = append(cfg.excludePresets, name)
		return nil
	})

	fs.Func("disable-rule", "exclude one exact detector ID after composition (repeatable)", func(id string) error {
		cfg.disableRules = append(cfg.disableRules, id)
		return nil
	})
	fs.Func("disable-check", "exclude one exact policy check ID after composition (repeatable)", func(id string) error {
		cfg.disableChecks = append(cfg.disableChecks, id)
		return nil
	})

	if err := fs.Parse(args); err != nil {
		return config{}, renderUsage(), err
	}
	if cfg.generate != "" && cfg.generate != "python-requirements" && cfg.generate != "maven-pom" {
		return config{}, renderUsage(), fmt.Errorf("unsupported generation format %q", cfg.generate)
	}
	if cfg.overwriteGenerated && cfg.generate == "" {
		return config{}, renderUsage(), fmt.Errorf("--overwrite-generated requires --generate")
	}

	if ignore != "" {
		cfg.ignoreDirs = parseIgnoreList(ignore)
	}

	if fs.NArg() > 1 {
		return config{}, renderUsage(), fmt.Errorf("expected at most one path argument")
	}
	if fs.NArg() == 1 {
		cfg.path = fs.Arg(0)
	}

	return cfg, renderUsage(), nil
}

func parseIgnoreList(value string) []string {
	parts := strings.Split(value, ",")
	ignoreDirs := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		ignoreDirs = append(ignoreDirs, part)
	}
	return ignoreDirs
}
