package rules

import (
	"fmt"
	"regexp"
	"slices"
)

type Options struct {
	IncludeDefaults bool
	Overrides       []Rule
	StateDir        string
	DisableOnce     bool
}

type compiled struct {
	Rule
	commandRe    *regexp.Regexp
	commandNotRe *regexp.Regexp
	fileRe       *regexp.Regexp
}

type RuleSet struct {
	rules []compiled
	once  *seenState
}

// Load builds the effective rule set. A rule whose regex does not compile
// is skipped and reported in the returned warnings — one broken rule must
// not disable the rest of the policy.
func Load(opts Options) (*RuleSet, []string, error) {
	var warnings []string
	var base []Rule
	if opts.IncludeDefaults {
		base = Defaults()
		for i := range base {
			base[i].Source = "default"
		}
	}
	merged := mergeRules(base, opts.Overrides)

	compiledRules := make([]compiled, 0, len(merged))
	for _, r := range merged {
		if r.Disabled {
			continue
		}
		c, err := compile(r)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("rule %s skipped: %v", r.ID, err))
			continue
		}
		compiledRules = append(compiledRules, c)
	}

	var once *seenState
	if !opts.DisableOnce {
		once = newSeenState(opts.StateDir)
	}
	return &RuleSet{rules: compiledRules, once: once}, warnings, nil
}

// Evaluate returns the first matching rule. Once-rules already seen for this
// session are skipped.
func (rs *RuleSet) Evaluate(in Input) (Rule, bool) {
	for _, c := range rs.rules {
		if !c.matches(in) {
			continue
		}
		if c.Once && rs.once != nil {
			if rs.once.seen(in.SessionID, c.ID) {
				continue
			}
			rs.once.mark(in.SessionID, c.ID)
		}
		return c.Rule, true
	}
	return Rule{}, false
}

// Rules returns the enabled rules in evaluation order.
func (rs *RuleSet) Rules() []Rule {
	out := make([]Rule, 0, len(rs.rules))
	for _, c := range rs.rules {
		out = append(out, c.Rule)
	}
	return out
}

func compile(r Rule) (compiled, error) {
	c := compiled{Rule: r}
	var err error
	if r.CommandRegex != "" {
		if c.commandRe, err = regexp.Compile(r.CommandRegex); err != nil {
			return compiled{}, fmt.Errorf("rule %s: command_regex: %w", r.ID, err)
		}
	}
	if r.CommandNotRegex != "" {
		if c.commandNotRe, err = regexp.Compile(r.CommandNotRegex); err != nil {
			return compiled{}, fmt.Errorf("rule %s: command_not_regex: %w", r.ID, err)
		}
	}
	if r.FileRegex != "" {
		if c.fileRe, err = regexp.Compile(r.FileRegex); err != nil {
			return compiled{}, fmt.Errorf("rule %s: file_regex: %w", r.ID, err)
		}
	}
	return c, nil
}

func (c compiled) matches(in Input) bool {
	if len(c.Tools) > 0 && !slices.Contains(c.Tools, in.ToolName) {
		return false
	}
	specified := c.commandRe != nil || c.commandNotRe != nil || c.fileRe != nil
	if !specified {
		return true
	}
	if c.commandNotRe != nil && c.commandNotRe.MatchString(in.Command) {
		return false
	}
	if c.commandRe != nil && !c.commandRe.MatchString(in.Command) {
		return false
	}
	if c.fileRe != nil && !c.fileRe.MatchString(in.FilePath) {
		return false
	}
	return true
}

// mergeRules replaces base rules by ID and appends new ones.
func mergeRules(base, overrides []Rule) []Rule {
	out := slices.Clone(base)
	for _, o := range overrides {
		idx := slices.IndexFunc(out, func(r Rule) bool { return r.ID == o.ID })
		if idx >= 0 {
			out[idx] = o
		} else {
			out = append(out, o)
		}
	}
	return out
}
