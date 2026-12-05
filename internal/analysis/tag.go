package analysis

import (
	"fmt"
	"strings"
)

// The keywords of a validate tag, which are not rules.
const (
	kwOmitEmpty = "omitempty"
	kwDive      = "dive"
	kwSkip      = "-"
)

// level is what a validate tag asks of one value: the field, or with dive
// each element of the previous level.
type level struct {
	omitEmpty bool
	rules     []ruleUse
}

// ruleUse is one rule of a tag: min=3 has the name min and the argument 3.
type ruleUse struct {
	name string
	args []string
}

// String spells the rule as in the tag.
func (r ruleUse) String() string {
	if len(r.args) == 0 {
		return r.name
	}
	return r.name + "=" + strings.Join(r.args, " ")
}

// parseTag parses the value of a validate tag, such as
// "required,dive,min=3": rules separated by commas, each with its arguments
// after = separated by spaces, which single quotes group. omitempty may start
// each level, and dive starts a new level for the elements. It returns one
// level per dive, plus one.
func parseTag(tag string) ([]level, error) {
	if strings.TrimSpace(tag) == "" {
		return nil, fmt.Errorf("the tag is empty; remove it, or write validate:\"-\" to leave the field out")
	}
	levels := []level{{}}
	for i, seg := range strings.Split(tag, ",") {
		cur := &levels[len(levels)-1]
		name, rawArgs, hasArgs := strings.Cut(seg, "=")
		if name != strings.TrimSpace(name) || name == "" {
			return nil, fmt.Errorf("rule %d is empty or has spaces around its name: %q", i+1, seg)
		}
		switch name {
		case kwOmitEmpty, kwDive:
			if hasArgs {
				return nil, fmt.Errorf("%s takes no arguments", name)
			}
			if name == kwDive {
				levels = append(levels, level{})
				continue
			}
			if cur.omitEmpty || len(cur.rules) > 0 {
				return nil, fmt.Errorf("omitempty must come first, or right after dive")
			}
			cur.omitEmpty = true
			continue
		case kwSkip:
			return nil, fmt.Errorf("- leaves the field out and goes alone: validate:\"-\"")
		}
		var args []string
		if hasArgs {
			var err error
			if args, err = splitArgs(rawArgs); err != nil {
				return nil, fmt.Errorf("%s: %v", name, err)
			}
			if len(args) == 0 {
				return nil, fmt.Errorf("%s= has no arguments; write %s alone, or its arguments after =", name, name)
			}
		}
		cur.rules = append(cur.rules, ruleUse{name: name, args: args})
	}
	if last := levels[len(levels)-1]; len(levels) > 1 && !last.omitEmpty && len(last.rules) == 0 {
		return nil, fmt.Errorf("dive must be followed by the rules of the elements")
	}
	return levels, nil
}

// splitArgs splits the arguments of a rule at spaces; 'single quotes' keep
// an argument with spaces together.
func splitArgs(s string) ([]string, error) {
	var (
		out    []string
		cur    strings.Builder
		quoted bool
		inArg  bool
	)
	for _, r := range s {
		switch {
		case r == '\'':
			quoted = !quoted
			inArg = true
		case r == ' ' && !quoted:
			if inArg {
				out = append(out, cur.String())
				cur.Reset()
				inArg = false
			}
		default:
			cur.WriteRune(r)
			inArg = true
		}
	}
	if quoted {
		return nil, fmt.Errorf("unterminated quote in %q", s)
	}
	if inArg {
		out = append(out, cur.String())
	}
	return out, nil
}
