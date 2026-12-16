package analyze

import (
	"regexp"
	"slices"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

// An unfiltered mapping of existing groups preserves their requirement sets.
// Check the loop variables before following the source dictionary.
var pythonExtraSetMapping = regexp.MustCompile(`^\*\*\s*\{\s*(\w+)\s*:\s*list\(\s*(?:(\w+)\s*\|\s*)?(\w+)\s*\)\s+for\s+\(?\s*(\w+)\s*,\s*(\w+)\s*\)?\s+in\s+(\w+)\.items\(\)\s*\}$`)

type pythonSetReader struct {
	source      []byte
	definitions map[string]*sitter.Node
	dicts       map[uint]map[string]*sitter.Node
	seen        map[uintptr]bool
	valid       map[uintptr]bool
	items       []string
}

func pythonSetupSetRequirements(source []byte, call *sitter.Node, definitions map[string]*sitter.Node) map[string][]string {
	r := pythonSetReader{source: source, definitions: definitions, dicts: map[uint]map[string]*sitter.Node{}}
	result := map[string][]string{}
	for _, arg := range namedChildren(call.ChildByFieldName("arguments")) {
		if arg.Kind() != "keyword_argument" {
			continue
		}
		keyword := arg.ChildByFieldName("name").Utf8Text(source)
		value := arg.ChildByFieldName("value")
		r.seen = map[uintptr]bool{}
		r.valid = map[uintptr]bool{}
		r.items = nil
		switch keyword {
		case "install_requires", "setup_requires", "tests_require":
			r.list(value)
		case "extras_require":
			r.extras(value)
		}
		slices.Sort(r.items)
		result[keyword] = slices.Compact(r.items)
	}
	return result
}

// Never substitute a later assignment into a previously constructed collection.
func (r *pythonSetReader) before(name string, pos uint) *sitter.Node {
	if n := r.definitions[name]; n != nil && n.EndByte() <= pos {
		return n
	}
	return nil
}

func (r *pythonSetReader) dictionary(n *sitter.Node) map[string]*sitter.Node {
	if n == nil || n.Kind() != "dictionary" {
		return nil
	}
	if d, ok := r.dicts[n.StartByte()]; ok {
		return d
	}
	d := map[string]*sitter.Node{}
	r.dicts[n.StartByte()] = nil
	for _, entry := range namedChildren(n) {
		if entry.Kind() == "comment" {
			continue
		}
		if entry.Kind() != "pair" {
			return nil
		}
		key, ok := pythonDependencyStringLiteral(entry.ChildByFieldName("key").Utf8Text(r.source))
		if !ok || d[key] != nil {
			return nil
		}
		d[key] = entry.ChildByFieldName("value")
	}
	r.dicts[n.StartByte()] = d
	return d
}

func (r *pythonSetReader) lookup(n *sitter.Node) *sitter.Node {
	name := n.ChildByFieldName("value")
	// Tree-sitter can attach the star to the receiver in {*groups["key"]}.
	if name.Kind() == "list_splat" {
		name = name.NamedChild(0)
	}
	key, ok := pythonDependencyStringLiteral(n.ChildByFieldName("subscript").Utf8Text(r.source))
	if !ok || n.NamedChildCount() != 2 || name.Kind() != "identifier" {
		return nil
	}
	return r.dictionary(r.before(name.Utf8Text(r.source), n.StartByte()))[key]
}

func (r *pythonSetReader) list(n *sitter.Node) {
	if n.Kind() != "call" || n.ChildByFieldName("function").Utf8Text(r.source) != "list" {
		return
	}
	args := n.ChildByFieldName("arguments")
	if args.NamedChildCount() == 1 {
		r.read(args.NamedChild(0))
	}
}

// A union is only safe if both operands are sets. Validate before
// collecting so a failed union cannot suppress a later valid use.
func (r *pythonSetReader) isSet(n *sitter.Node) bool {
	if n == nil {
		return false
	}
	if valid, ok := r.valid[n.Id()]; ok {
		return valid
	}
	var ok bool
	switch n.Kind() {
	case "set":
		ok = true
	case "identifier":
		ok = r.isSet(r.before(n.Utf8Text(r.source), n.StartByte()))
	case "subscript":
		ok = r.isSet(r.lookup(n))
	case "parenthesized_expression":
		ok = r.isSet(n.NamedChild(0))
	case "binary_operator":
		ok = n.ChildByFieldName("operator").Kind() == "|" && r.isSet(n.ChildByFieldName("left")) && r.isSet(n.ChildByFieldName("right"))
	}
	r.valid[n.Id()] = ok
	return ok
}

// Visit each set once per keyword, even when repeated splats form a diamond.
func (r *pythonSetReader) read(n *sitter.Node) {
	if !r.isSet(n) || r.seen[n.Id()] {
		return
	}
	r.seen[n.Id()] = true
	switch n.Kind() {
	case "identifier":
		r.read(r.before(n.Utf8Text(r.source), n.StartByte()))
	case "subscript":
		r.read(r.lookup(n))
	case "parenthesized_expression":
		r.read(n.NamedChild(0))
	case "binary_operator":
		r.read(n.ChildByFieldName("left"))
		r.read(n.ChildByFieldName("right"))
	case "set":

		for _, item := range namedChildren(n) {
			if item.Kind() == "list_splat" {
				r.read(item.NamedChild(0))
				continue
			}
			if item.Kind() == "subscript" {
				if item.ChildByFieldName("value").Kind() == "list_splat" {
					r.read(r.lookup(item))
					continue
				}
				item = r.lookup(item)
			}
			if item != nil && item.Kind() == "string" {
				if value, ok := pythonDependencyStringLiteral(item.Utf8Text(r.source)); ok {
					r.items = append(r.items, value)
				}
			}
		}
	}
}

func (r *pythonSetReader) extras(n *sitter.Node) {
	if n.Kind() != "dictionary" {
		return
	}
	groups := map[string]*sitter.Node{}
	var shared *sitter.Node
	for _, entry := range namedChildren(n) {
		switch entry.Kind() {
		case "comment":
			continue
		case "pair":
			k, ok := pythonDependencyStringLiteral(entry.ChildByFieldName("key").Utf8Text(r.source))
			if !ok || groups[k] != nil {
				return
			}
			groups[k] = entry

		case "dictionary_splat":
			m := pythonExtraSetMapping.FindStringSubmatch(strings.TrimSpace(entry.Utf8Text(r.source)))
			if m == nil {
				return
			}
			key, base, value, loopKey, loopValue, mapping := m[1], m[2], m[3], m[4], m[5], m[6]
			if key != loopKey || value != loopValue || key == value || base == key || base == value {
				return
			}
			d := r.dictionary(r.before(mapping, entry.StartByte()))
			if len(d) == 0 {
				return
			}
			if base != "" {
				if shared != nil {
					return
				}
				shared = r.before(base, entry.StartByte())
				if shared == nil || shared.Kind() != "set" {
					return
				}
			}
			for k, v := range d {
				if groups[k] != nil {
					return
				}
				groups[k] = v
			}
		default:
			return
		}
	}
	if shared != nil {
		r.read(shared)
	}
	for _, value := range groups {
		if value.Kind() == "pair" {
			r.list(value.ChildByFieldName("value"))
		} else {
			r.read(value)
		}
	}
}
