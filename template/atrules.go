package template

import "strings"

// checkContainer reports OUI0105 for a container query the renderer does not
// evaluate (CSS Conditional 5 section 4): "@container [name] condition".
func (p *cssParser) checkContainer(r *Rule) {
	for _, part := range splitSelectorList(r.Prelude) {
		if msg := containerProblem(part.text); msg != "" {
			p.fail(r.Start.Offset, "OUI0105", msg)
			return
		}
	}
}

func containerProblem(q string) string {
	words := components(q)
	if len(words) > 0 && words[0][0] != '(' && !strings.Contains(words[0], "(") && !strings.EqualFold(words[0], "not") {
		switch strings.ToLower(words[0]) {
		case "none", "and", "or":
			return "a container cannot be named " + words[0]
		}
		words = words[1:]
	}
	if len(words) == 0 {
		return "@container needs a condition, such as (min-width: 400px)"
	}
	return conditionProblem(words, 0)
}

// conditionProblem checks "not x", "x and y ..." or "x or y ...".
func conditionProblem(words []string, depth int) string {
	if depth > MaxDepth {
		return "the condition is nested too deeply"
	}
	if strings.EqualFold(words[0], "not") {
		if len(words) != 2 {
			return "write not before one condition in parentheses"
		}
		return inParensProblem(words[1], depth)
	}
	op := ""
	for i, w := range words {
		if i%2 == 0 {
			if m := inParensProblem(w, depth); m != "" {
				return m
			}
			continue
		}
		lw := strings.ToLower(w)
		if lw != "and" && lw != "or" || i == len(words)-1 {
			return "expected and or or between conditions"
		}
		if op != "" && op != lw {
			return "and and or cannot be mixed without parentheses"
		}
		op = lw
	}
	return ""
}

func inParensProblem(w string, depth int) string {
	open := strings.IndexByte(w, '(')
	if open < 0 || w[len(w)-1] != ')' {
		return "expected a condition in parentheses, not " + w
	}
	inner := strings.TrimSpace(w[open+1 : len(w)-1])
	switch fn := strings.ToLower(w[:open]); fn {
	case "":
	case "style":
		if inner == "" {
			return "style() needs a custom property"
		}
		return styleQueryProblem(inner, depth+1)
	case "scroll-state":
		return "scroll-state() is never answered by the renderer, so these rules would not apply"
	default:
		return fn + "() is not a container query the renderer evaluates"
	}
	words := components(inner)
	if len(words) == 0 {
		return "a condition is empty"
	}
	if words[0][0] == '(' || strings.EqualFold(words[0], "not") || strings.HasPrefix(strings.ToLower(words[0]), "style(") ||
		strings.HasPrefix(strings.ToLower(words[0]), "scroll-state(") {
		return conditionProblem(words, depth+1)
	}
	return featureProblem(inner)
}

func styleQueryProblem(inner string, depth int) string {
	words := components(inner)
	if len(words) > 0 && (words[0][0] == '(' || strings.EqualFold(words[0], "not")) {
		if depth > MaxDepth {
			return "the condition is nested too deeply"
		}
		return ""
	}
	if !strings.HasPrefix(inner, "--") {
		return "style() queries custom properties only"
	}
	return ""
}

// containerFeatures are the size features, with the kind of value each takes.
var containerFeatures = map[string]string{
	"width": "length", "height": "length", "inline-size": "length", "block-size": "length",
	"aspect-ratio": "ratio", "orientation": "orientation",
}

func featureProblem(s string) string {
	if i := strings.IndexByte(s, ':'); i >= 0 {
		name := strings.ToLower(strings.TrimSpace(s[:i]))
		base := name
		if strings.HasPrefix(name, "min-") || strings.HasPrefix(name, "max-") {
			base = name[4:]
			if base == "orientation" {
				base = name
			}
		}
		kind, ok := containerFeatures[base]
		if !ok {
			return "unknown container feature " + name
		}
		return featureValueProblem(base, kind, s[i+1:])
	}
	// A boolean feature, or the range syntax: name op value, value op name,
	// value op name op value.
	var parts, ops []string
	depth, at := 0, 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '(':
			depth++
		case c == ')':
			depth--
		case depth == 0 && (c == '<' || c == '>' || c == '='):
			parts = append(parts, strings.TrimSpace(s[at:i]))
			op := string(c)
			if c != '=' && i+1 < len(s) && s[i+1] == '=' {
				op += "="
				i++
			}
			ops = append(ops, op)
			at = i + 1
		}
	}
	parts = append(parts, strings.TrimSpace(s[at:]))
	isName := func(x string) bool { _, ok := containerFeatures[strings.ToLower(x)]; return ok }
	name := -1
	for i, x := range parts {
		if isName(x) {
			name = i
			break
		}
	}
	switch {
	case name < 0:
		return "unknown container feature " + parts[0]
	case len(parts) > 3 || len(parts) == 3 && (name != 1 || ops[0][0] != ops[1][0] || ops[0] == "="):
		return "a range is written value < feature < value"
	}
	base := strings.ToLower(parts[name])
	if len(parts) > 1 && base == "orientation" {
		return "orientation is not a range feature"
	}
	for i, x := range parts {
		if i == name {
			continue
		}
		if m := featureValueProblem(base, containerFeatures[base], x); m != "" {
			return m
		}
	}
	return ""
}

func featureValueProblem(name, kind, value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	bad := "\"" + v + "\" is not a value of " + name
	if substituted(v) {
		return ""
	}
	switch kind {
	case "orientation":
		if v != "portrait" && v != "landscape" {
			return bad
		}
	case "ratio":
		for i, x := range strings.Split(v, "/") {
			x = strings.TrimSpace(x)
			if n, unit, ok := dimension(x); i > 1 || !mathFunction(x) && (!ok || unit != "" || n < 0) {
				return bad
			}
		}
	default:
		if mathFunction(v) {
			return ""
		}
		n, unit, ok := dimension(v)
		if !ok || unit == "" && n != 0 || unit != "" && !lengthUnit(unit) {
			return bad
		}
	}
	return ""
}

// components splits s at top-level whitespace; a parenthesised or function
// group is one component, and a group closes its component.
func components(s string) []string {
	var out []string
	depth, start := 0, -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		if depth == 0 && isSpace(c) {
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
		switch c {
		case '(':
			depth++
		case ')':
			if depth--; depth <= 0 {
				out = append(out, s[start:i+1])
				start, depth = -1, 0
			}
		case '"', '\'':
			i = skipString(s, i)
		case '\\':
			i++
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

// checkDescriptorRule reports OUI0106 for an @property or @counter-style rule
// the renderer would drop (CSS Properties and Values API 1 section 2, CSS
// Counter Styles 3 section 2).
func (p *cssParser) checkDescriptorRule(r *Rule) {
	name := r.Prelude
	fail := func(off int, msg string) { p.fail(off, "OUI0106", msg) }
	switch r.At {
	case "counter-style":
		switch lower := strings.ToLower(name); {
		case !customIdent(name) || lower == "none":
			fail(r.Start.Offset, "@counter-style needs a name that is an identifier other than none")
		}
	case "property":
		if len(name) < 3 || !strings.HasPrefix(name, "--") || !identifier(name) {
			fail(r.Start.Offset, "@property needs a custom property name, such as --gap")
			return
		}
		find := func(n string) *Decl {
			for i := len(r.Decls) - 1; i >= 0; i-- {
				if strings.EqualFold(r.Decls[i].Name, n) {
					return &r.Decls[i]
				}
			}
			return nil
		}
		syntax, inherits, initial := find("syntax"), find("inherits"), find("initial-value")
		universal := false
		switch {
		case syntax == nil:
			fail(r.Start.Offset, "@property "+name+" needs a syntax descriptor")
		case !quoted(syntax.Value):
			fail(syntax.ValuePos.Offset, "syntax must be a quoted string, such as \"<length>\"")
		default:
			universal = strings.TrimSpace(syntax.Value[1:len(syntax.Value)-1]) == "*"
		}
		switch {
		case inherits == nil:
			fail(r.Start.Offset, "@property "+name+" needs inherits: true or false")
		case !strings.EqualFold(inherits.Value, "true") && !strings.EqualFold(inherits.Value, "false"):
			fail(inherits.ValuePos.Offset, "inherits must be true or false")
		}
		if initial == nil && syntax != nil && quoted(syntax.Value) && !universal {
			fail(r.Start.Offset, "@property "+name+" needs an initial-value unless its syntax is \"*\"")
		}
	}
}

func quoted(s string) bool {
	return len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && skipString(s, 0) == len(s)-1
}

func identifier(s string) bool {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\':
			i++
		case !isIdentChar(c) && c < 0x80:
			return false
		}
	}
	return s != ""
}

// customIdent reports whether s can name something (CSS Values 4 section 4.2).
func customIdent(s string) bool {
	if !identifier(s) || s[0] >= '0' && s[0] <= '9' || s == "-" || len(s) > 1 && s[0] == '-' && s[1] >= '0' && s[1] <= '9' {
		return false
	}
	l := strings.ToLower(s)
	return !globalKeywords[l] && l != "default"
}
