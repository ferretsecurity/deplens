package analyze

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
	tstypescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
	"golang.org/x/net/html"
)

var (
	importMapImportsRegexp = regexp.MustCompile(`(?is)"imports"\s*:\s*\{(.*?)\}`)
	importMapHTTPURLRegexp = regexp.MustCompile(`(?is)"[^"]+"\s*:\s*"(https?://[^"]+)"`)
)

type htmlMatcherConfig struct {
	ExternalScripts bool `yaml:"external_scripts"`
}

type htmlExternalScriptsParser struct{}

func newHTMLMatcher(raw htmlMatcherConfig) (sourceAnalyzer, error) {
	if !raw.ExternalScripts {
		return nil, fmt.Errorf("html.external_scripts: must be true")
	}
	return htmlExternalScriptsParser{}, nil
}

func (p htmlExternalScriptsParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var dependencies []DependencyReference
	add := func(raw string, stylesheet bool) {
		raw = strings.TrimSpace(raw)
		if dep, ok := cdnjsDependency(raw); ok {
			dependencies = append(dependencies, dep)
		} else if scheme, _, ok := strings.Cut(raw, "://"); !stylesheet && ok && (strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "https")) {
			dependencies = append(dependencies, DependencyReference{Raw: raw})
		}
	}

	if err := scanHTMLAssets(content, true, add); err != nil {
		return sourceAnalyzerResult{}, err
	}
	if len(dependencies) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return semanticAnalyzerResult(dependencies, nil), nil
}

// IE hid some conditional markup inside comments. The tokenizer already
// reads tags in the alternative form that exposes markup to other browsers.
var ieCondition = regexp.MustCompile(`(?is)^<!--\[if\s+(?:IE|(?:(?:lt|lte|gt|gte)\s+)?IE\s+(?:[5-9]|10)(?:\.\d+)?)\s*\]>(.*)<!\[endif\]-->$`)

func scanHTMLAssets(content []byte, allowConditions bool, add func(string, bool)) error {
	tokens := html.NewTokenizer(bytes.NewReader(content))
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			break
		}
		if allowConditions && kind == html.CommentToken {
			if match := ieCondition.FindSubmatch(tokens.Raw()); match != nil {
				if err := scanHTMLAssets(match[1], false, add); err != nil {
					return err
				}
			}
			continue
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		tag, more := tokens.TagName()
		script := string(tag) == "script"
		if !script && string(tag) != "link" {
			continue
		}
		var src, typ, href, rel string
		for more {
			key, value, next := tokens.TagAttr()
			more = next
			switch string(key) {
			case "src":
				src = string(value)
			case "type":
				typ = string(value)
			case "href":
				href = string(value)
			case "rel":
				rel = string(value)
			}
		}
		if !script {
			for _, token := range strings.Fields(rel) {
				if strings.EqualFold(token, "stylesheet") {
					add(href, true)
					break
				}
			}
			continue
		}
		if src != "" {
			add(src, false)
			continue
		}
		if kind == html.SelfClosingTagToken || tokens.Next() != html.TextToken {
			continue
		}
		body := tokens.Text()
		if strings.EqualFold(typ, "importmap") {
			for _, imports := range importMapImportsRegexp.FindAllStringSubmatch(string(body), -1) {
				for _, item := range importMapHTTPURLRegexp.FindAllStringSubmatch(imports[1], -1) {
					add(item[1], false)
				}
			}
			continue
		}
		if err := scanHTMLModuleImports(body, add); err != nil {
			return err
		}
	}
	return nil
}

// The existing TypeScript grammar also reads JavaScript imports, comments and
// literals, so examples inside strings or comments cannot become dependencies.
func scanHTMLModuleImports(content []byte, add func(string, bool)) error {
	if !bytes.Contains(content, []byte("import")) {
		return nil
	}
	parser := sitter.NewParser()
	defer parser.Close()
	if err := parser.SetLanguage(sitter.NewLanguage(tstypescript.LanguageTypescript())); err != nil {
		return fmt.Errorf("configure HTML script parser: %w", err)
	}
	tree := parser.Parse(content, nil)
	defer tree.Close()
	for _, node := range namedChildren(tree.RootNode()) {
		if node.Kind() != "import_statement" {
			continue
		}
		source := node.ChildByFieldName("source")
		if source == nil || source.Kind() != "string" {
			continue
		}
		raw := nodeText(source, content)
		if len(raw) >= 2 {
			add(raw[1:len(raw)-1], false)
		}
	}
	return nil
}

var cdnjsAssetPath = regexp.MustCompile(`^/ajax/libs/([a-zA-Z0-9_][a-zA-Z0-9_.+-]*)/([a-zA-Z0-9][a-zA-Z0-9_.+-]*)/[^/].*$`)

func cdnjsDependency(raw string) (DependencyReference, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || !strings.EqualFold(u.Host, "cdnjs.cloudflare.com") {
		return DependencyReference{}, false
	}
	if (u.Scheme != "" && u.Scheme != "https" && u.Scheme != "http") || strings.Contains(u.Path, "/../") {
		return DependencyReference{}, false
	}
	parts := cdnjsAssetPath.FindStringSubmatch(u.EscapedPath())
	if parts == nil {
		return DependencyReference{}, false
	}
	return DependencyReference{
		Raw: raw, Name: parts[1], Version: parts[2],
		PackageType: "generic", SourceGroup: "cdnjs", OriginKind: OriginURL,
		Scope: ScopeRuntime, Relationship: RelationshipDirect,
		Attributes: map[string]string{"source_url": raw},
	}, true
}
