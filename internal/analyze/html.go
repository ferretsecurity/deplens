package analyze

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var (
	moduleImportRegexp     = regexp.MustCompile(`(?is)\bimport\s+(?:[^"'()]+?\s+from\s+)?(?:"(https?://[^"]+)"|'(https?://[^']+)')`)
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

	scanHTMLAssets(content, true, add)
	if len(dependencies) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return semanticAnalyzerResult(dependencies, nil), nil
}

// IE hid some conditional markup inside comments. The tokenizer already
// reads tags in the alternative form that exposes markup to other browsers.
var ieCondition = regexp.MustCompile(`(?is)^<!--\[if\s+(?:IE|(?:(?:lt|lte|gt|gte)\s+)?IE\s+(?:[5-9]|10)(?:\.\d+)?)\s*\]>(.*)<!\[endif\]-->$`)

func scanHTMLAssets(content []byte, allowConditions bool, add func(string, bool)) {
	tokens := html.NewTokenizer(bytes.NewReader(content))
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			break
		}
		if allowConditions && kind == html.CommentToken {
			if match := ieCondition.FindSubmatch(tokens.Raw()); match != nil {
				scanHTMLAssets(match[1], false, add)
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
		body := string(tokens.Text())
		if strings.EqualFold(typ, "importmap") {
			for _, imports := range importMapImportsRegexp.FindAllStringSubmatch(body, -1) {
				for _, item := range importMapHTTPURLRegexp.FindAllStringSubmatch(imports[1], -1) {
					add(item[1], false)
				}
			}
			continue
		}
		for _, item := range moduleImportRegexp.FindAllStringSubmatch(body, -1) {
			add(item[1]+item[2], false)
		}
	}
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
