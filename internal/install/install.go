// Package install scaffolds agentctl wiring into a target repository.
package install

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

// hookCommand doubles as the management marker: an existing settings file is
// only overwritten when it already routes hooks through agentctl.
const hookCommand = "agentctl hook pretool-use"

//go:embed data/settings.template.json
var settingsTemplate []byte

var ErrForeignSettings = errors.New("existing .claude/settings.json is not managed by agentctl — pass --force to overwrite")

type Options struct {
	Dir    string
	Force  bool
	DryRun bool
	Global bool
	Color  bool
}

// InstallPlan is the result of evaluating an install without writing it.
type InstallPlan struct {
	Target        string
	Content       []byte
	Diff          string
	Changed       bool
	BackupPath    string
	BackupContent []byte
}

// Plan evaluates the install for a target and renders a colored diff
// against the current content.
func Plan(opts Options) (InstallPlan, error) {
	target, err := resolveTarget(opts)
	if err != nil {
		return InstallPlan{}, err
	}

	raw, readErr := os.ReadFile(target) // #nosec G304 -- operator-selected target
	var out []byte
	switch {
	case readErr != nil:
		out = []byte(settingsTemplate)
	case opts.Global:
		if out, err = mergeOrKeep(raw); err != nil {
			return InstallPlan{}, fmt.Errorf("%s: %w", target, err)
		}
	case strings.Contains(string(raw), hookCommand):
		if out, err = mergeOrKeep(raw); err != nil {
			return InstallPlan{}, fmt.Errorf("%s: %w", target, err)
		}
	case opts.Force:
		out = []byte(settingsTemplate)
	default:
		return InstallPlan{}, fmt.Errorf("%s: %w", target, ErrForeignSettings)
	}

	plan := InstallPlan{
		Target:  target,
		Content: out,
		Changed: readErr != nil || !bytes.Equal(raw, out),
		Diff:    Diff(target, rawOrEmpty(raw, readErr), out, opts.Color),
	}
	if opts.Global && readErr == nil && plan.Changed {
		plan.BackupPath = target + ".agentctl-backup"
		plan.BackupContent = raw
	}
	return plan, nil
}

func rawOrEmpty(raw []byte, readErr error) []byte {
	if readErr != nil {
		return nil
	}
	return raw
}

// sections pulls the managed blocks out of the embedded template.
func sections() (hooks, statusLine, permissions, sandbox json.RawMessage, err error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(settingsTemplate, &doc); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("embedded template: %w", err)
	}
	return doc["hooks"], doc["statusLine"], doc["permissions"], doc["sandbox"], nil
}

func resolveTarget(opts Options) (string, error) {
	if !opts.Global {
		dir := opts.Dir
		if dir == "" {
			dir = "."
		}
		return filepath.Join(dir, ".claude", "settings.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home: %w", err)
	}
	return filepath.Join(home, ".claude", "settings.json"), nil
}

// mergeOrKeep merges the managed blocks into raw, but keeps the original
// bytes when the merge is semantically a no-op — so re-running install on
// an up-to-date file neither rewrites nor reformats it.
func mergeOrKeep(raw []byte) ([]byte, error) {
	merged, err := mergePreserving(raw)
	if err != nil {
		return nil, err
	}
	if jsonEqualBytes(raw, merged) {
		return raw, nil
	}
	return merged, nil
}

// mergeMode is how a template section claims an existing block.
type mergeMode int

const (
	// mergeDeep unions arrays and adopts missing keys; existing scalars win.
	// Shape-agnostic: new keys of any harness settings flow through.
	mergeDeep mergeMode = iota
	// mergeReplace makes the template's block the whole value.
	mergeReplace
	// mergeManaged replaces agentctl-owned entries, keeps foreign ones.
	mergeManaged
)

// managedSections is the merge policy for the template's top-level blocks:
// semantics live here, everything below the sections merges generically.
var managedSections = []struct {
	name string
	mode mergeMode
}{
	{"hooks", mergeManaged},
	{"statusLine", mergeReplace},
	{"permissions", mergeDeep},
	{"sandbox", mergeDeep},
}

// mergePreserving merges the managed blocks into raw and keeps every other
// top-level key untouched.
func mergePreserving(raw []byte) ([]byte, error) {
	hooks, statusLine, permissions, sandbox, err := sections()
	if err != nil {
		return nil, err
	}
	template := map[string]json.RawMessage{
		"hooks":       hooks,
		"statusLine":  statusLine,
		"permissions": permissions,
		"sandbox":     sandbox,
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	for _, section := range managedSections {
		if len(doc[section.name]) == 0 && len(template[section.name]) == 0 {
			continue // neither side declares the section
		}
		merged, err := mergeSectionValues(doc[section.name], template[section.name], section.mode)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", section.name, err)
		}
		if merged != nil {
			encoded, err := json.Marshal(merged)
			if err != nil {
				return nil, err
			}
			doc[section.name] = encoded
		}
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// decodeJSON parses a non-empty document into generic values.
func decodeJSON(raw json.RawMessage) (any, error) {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	return value, nil
}

// mergeSectionValues applies a section's merge mode to one block; the caller
// guarantees at least one side is non-empty.
func mergeSectionValues(existing, template json.RawMessage, mode mergeMode) (any, error) {
	if len(template) == 0 {
		return decodeJSON(existing)
	}
	tmplValue, err := decodeJSON(template)
	if err != nil {
		return nil, fmt.Errorf("template: %w", err)
	}
	if mode == mergeReplace {
		return tmplValue, nil
	}
	if mode == mergeManaged {
		return mergeHooks(existing, template)
	}
	if len(existing) == 0 {
		return tmplValue, nil
	}
	exValue, err := decodeJSON(existing)
	if err != nil {
		return nil, fmt.Errorf("existing: %w", err)
	}
	return deepMerge(exValue, tmplValue), nil
}

// deepMerge fuses template into existing: objects merge key by key, arrays
// union with existing entries first, existing scalars win, and template-only
// keys are adopted. Works for any settings shape, so new template keys reach
// already-configured machines without per-key code.
func deepMerge(existing, template any) any {
	switch ex := existing.(type) {
	case map[string]any:
		tm, ok := template.(map[string]any)
		if !ok {
			return existing
		}
		out := make(map[string]any, len(ex)+len(tm))
		maps.Copy(out, tm)
		for k, v := range ex {
			if tmv, ok := tm[k]; ok {
				out[k] = deepMerge(v, tmv)
				continue
			}
			out[k] = v
		}
		return out
	case []any:
		ta, ok := template.([]any)
		if !ok {
			return existing
		}
		return unionValues(ex, ta)
	default:
		return existing
	}
}

// unionValues merges two JSON value arrays, existing entries first, deduped
// by canonical encoding so re-runs stay idempotent.
func unionValues(existing, template []any) []any {
	seen := map[string]bool{}
	out := make([]any, 0, len(existing)+len(template))
	add := func(value any) {
		key, err := json.Marshal(value)
		if err != nil {
			return
		}
		if !seen[string(key)] {
			seen[string(key)] = true
			out = append(out, value)
		}
	}
	for _, v := range existing {
		add(v)
	}
	for _, v := range template {
		add(v)
	}
	return out
}

// managedHookMarker marks hook entries owned by agentctl: any hook whose
// command mentions agentctl is replaced on merge, everything else survives.
const managedHookMarker = "agentctl"

// mergeHooks replaces agentctl-owned hook entries with the template's set and
// keeps foreign entries (other tools may own SessionStart hooks too).
func mergeHooks(existing, template json.RawMessage) (json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	if len(existing) > 0 {
		if err := json.Unmarshal(existing, &out); err != nil {
			return nil, fmt.Errorf("existing hooks: %w", err)
		}
	}
	var tmpl map[string]json.RawMessage
	if err := json.Unmarshal(template, &tmpl); err != nil {
		return nil, fmt.Errorf("template hooks: %w", err)
	}
	for event, wanted := range tmpl {
		out[event] = mergeHookEvent(out[event], wanted)
	}
	return json.Marshal(out)
}

func mergeHookEvent(existing, wanted json.RawMessage) json.RawMessage {
	var current []any
	if len(existing) > 0 {
		_ = json.Unmarshal(existing, &current)
	}
	var kept []any
	for _, entry := range current {
		group, ok := entry.(map[string]any)
		if !ok {
			kept = append(kept, entry)
			continue
		}
		hooks, _ := group["hooks"].([]any)
		foreign := foreignHooks(hooks)
		if len(foreign) == 0 {
			continue // agentctl-owned group - the template re-adds its own
		}
		group["hooks"] = foreign
		kept = append(kept, group)
	}
	var additions []any
	if len(wanted) > 0 {
		_ = json.Unmarshal(wanted, &additions)
	}
	out, _ := json.Marshal(append(kept, additions...))
	return out
}

func foreignHooks(hooks []any) []any {
	var out []any
	for _, h := range hooks {
		hook, ok := h.(map[string]any)
		if !ok {
			out = append(out, h)
			continue
		}
		if cmd, _ := hook["command"].(string); strings.Contains(cmd, managedHookMarker) {
			continue
		}
		out = append(out, h)
	}
	return out
}

// jsonEqualBytes compares two JSON documents semantically (key order and
// whitespace insensitive).
func jsonEqualBytes(a, b []byte) bool {
	var av, bv any
	if json.Unmarshal(a, &av) != nil || json.Unmarshal(b, &bv) != nil {
		return false
	}
	ac, aerr := json.Marshal(av)
	bc, berr := json.Marshal(bv)
	if aerr != nil || berr != nil {
		return false
	}
	return bytes.Equal(ac, bc)
}

// Run applies the plan: writes the settings file (and the global backup
// when one is planned). Dry-run resolves and returns the target only.
func Run(opts Options) ([]string, error) {
	plan, err := Plan(opts)
	if err != nil {
		return nil, err
	}
	if opts.DryRun {
		return []string{plan.Target}, nil
	}
	if plan.BackupPath != "" {
		if err := os.WriteFile(plan.BackupPath, plan.BackupContent, 0o600); err != nil {
			return nil, fmt.Errorf("write backup: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(plan.Target), 0o750); err != nil {
		return nil, fmt.Errorf("create .claude dir: %w", err)
	}
	if err := os.WriteFile(plan.Target, plan.Content, 0o600); err != nil {
		return nil, fmt.Errorf("write settings: %w", err)
	}
	return []string{plan.Target}, nil
}
