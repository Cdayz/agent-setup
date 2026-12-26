// Package setup converges shared agents config from ~/.agents into harness
// config dirs: skills, the constitution file, and per-project memory.
package setup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ErrForeignEntry reports destinations that exist as real files or dirs and
// are not managed by agentctl.
var ErrForeignEntry = errors.New("destination is not managed by agentctl — pass --force to replace")

type Options struct {
	AgentsDir string
	ClaudeDir string
	Force     bool
	DryRun    bool
	// HomeFiles is the embedded home content (constitution, skills); nil
	// disables materialization (tests).
	HomeFiles fs.FS
}

type ActionOp string

const (
	OpUnchanged ActionOp = "unchanged"
	OpLink      ActionOp = "link"
	OpRelink    ActionOp = "relink"
	OpAdopt     ActionOp = "adopt"
	OpReplace   ActionOp = "replace"
	OpCreate    ActionOp = "create"
	OpSync      ActionOp = "synced"
	OpSkip      ActionOp = "skip"
)

type Action struct {
	Op     ActionOp
	Source string
	Target string
	Backup string
	Reason string
}

type entryKind int

const (
	entryDir entryKind = iota
	entryFile
)

type link struct {
	source string
	target string
	kind   entryKind
}

// Run converges every managed path and seeds canonical files nothing
// adopted. Applying without Force fails when a destination is not managed.
func Run(opts Options) ([]Action, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("resolve home: %w", err)
	}
	if opts.AgentsDir == "" {
		opts.AgentsDir = filepath.Join(home, ".agents")
	}
	if opts.ClaudeDir == "" {
		opts.ClaudeDir = filepath.Join(home, ".claude")
	}

	materialized, err := MaterializeHome(opts.AgentsDir, opts.HomeFiles)
	if err != nil {
		return nil, err
	}

	memoryLinks, err := collectMemoryLinks(opts)
	if err != nil {
		return nil, err
	}
	links := append(staticLinks(opts), memoryLinks...)

	var actions []Action
	var foreign []string
	for _, l := range links {
		action, err := converge(l, opts)
		if err != nil {
			return nil, err
		}
		if action.Op == OpSkip && !opts.DryRun {
			foreign = append(foreign, action.Target)
		}
		actions = append(actions, action)
	}

	seedActions, err := seedSources(opts)
	if err != nil {
		return nil, err
	}
	if len(foreign) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrForeignEntry, strings.Join(foreign, ", "))
	}
	return append(materialized, append(actions, seedActions...)...), nil
}

func staticLinks(opts Options) []link {
	return []link{
		{
			source: filepath.Join(opts.AgentsDir, "skills"),
			target: filepath.Join(opts.ClaudeDir, "skills"),
			kind:   entryDir,
		},
		{
			source: filepath.Join(opts.AgentsDir, "AGENTS.md"),
			target: filepath.Join(opts.ClaudeDir, "CLAUDE.md"),
			kind:   entryFile,
		},
	}
}

// collectMemoryLinks wires every harness project that already has a memory
// dir; projects without one are left for a later run.
func collectMemoryLinks(opts Options) ([]link, error) {
	projectsDir := filepath.Join(opts.ClaudeDir, "projects")
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("list %s: %w", projectsDir, err)
	}
	var links []link
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		target := filepath.Join(projectsDir, entry.Name(), "memory")
		if _, err := os.Lstat(target); err != nil {
			continue
		}
		links = append(links, link{
			source: filepath.Join(opts.AgentsDir, "memory", entry.Name()),
			target: target,
			kind:   entryDir,
		})
	}
	return links, nil
}

func converge(l link, opts Options) (Action, error) {
	info, err := os.Lstat(l.target)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return Action{}, fmt.Errorf("stat %s: %w", l.target, err)
		}
		return materialize(l, opts)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return reconvSymlink(l, opts)
	}
	return convergeEntry(l, opts)
}

// materialize links a missing destination, creating the canonical source on
// demand (an empty dir, or an empty file for the constitution).
func materialize(l link, opts Options) (Action, error) {
	if opts.DryRun {
		return Action{Op: OpLink, Source: l.source, Target: l.target}, nil
	}
	if err := ensureSource(l); err != nil {
		return Action{}, err
	}
	if err := os.MkdirAll(filepath.Dir(l.target), 0o755); err != nil {
		return Action{}, fmt.Errorf("create %s: %w", filepath.Dir(l.target), err)
	}
	if err := os.Symlink(l.source, l.target); err != nil {
		return Action{}, fmt.Errorf("link %s: %w", l.target, err)
	}
	return Action{Op: OpLink, Source: l.source, Target: l.target}, nil
}

func ensureSource(l link) error {
	_, err := os.Lstat(l.source)
	if err == nil {
		return nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("stat %s: %w", l.source, err)
	}
	if l.kind != entryDir {
		return nil // file sources belong to seedSources, never created here
	}
	if err := os.MkdirAll(l.source, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", l.source, err)
	}
	return nil
}

func reconvSymlink(l link, opts Options) (Action, error) {
	same, err := resolvesTo(l.target, l.source)
	if err != nil {
		return Action{}, err
	}
	if same {
		return Action{Op: OpUnchanged, Source: l.source, Target: l.target}, nil
	}
	if opts.DryRun {
		return Action{Op: OpRelink, Source: l.source, Target: l.target}, nil
	}
	if err := ensureSource(l); err != nil {
		return Action{}, err
	}
	if err := os.Remove(l.target); err != nil {
		return Action{}, fmt.Errorf("remove %s: %w", l.target, err)
	}
	if err := os.Symlink(l.source, l.target); err != nil {
		return Action{}, fmt.Errorf("link %s: %w", l.target, err)
	}
	return Action{Op: OpRelink, Source: l.source, Target: l.target}, nil
}

// resolvesTo reports whether the destination symlink ends up at the source,
// tolerating relative links; a dangling link or a missing source is never
// "same".
func resolvesTo(symlinkPath, sourcePath string) (bool, error) {
	resolvedSymlink, err := filepath.EvalSymlinks(symlinkPath)
	if err != nil {
		return false, nil
	}
	resolvedSource, err := filepath.EvalSymlinks(sourcePath)
	if err != nil {
		return false, nil
	}
	return resolvedSymlink == resolvedSource, nil
}

// convergeEntry moves existing destination content into a missing canonical
// source (adopt), skips unmanaged destinations, or replaces them under Force.
func convergeEntry(l link, opts Options) (Action, error) {
	_, sourceErr := os.Lstat(l.source)
	switch {
	case errors.Is(sourceErr, fs.ErrNotExist):
		return adopt(l, opts)
	case sourceErr != nil:
		return Action{}, fmt.Errorf("stat %s: %w", l.source, sourceErr)
	case !opts.Force:
		return Action{Op: OpSkip, Target: l.target, Reason: "not managed by agentctl — pass --force"}, nil
	default:
		return replaceExisting(l, opts)
	}
}

func adopt(l link, opts Options) (Action, error) {
	if opts.DryRun {
		return Action{Op: OpAdopt, Source: l.source, Target: l.target}, nil
	}
	if err := os.MkdirAll(filepath.Dir(l.source), 0o755); err != nil {
		return Action{}, fmt.Errorf("create %s: %w", filepath.Dir(l.source), err)
	}
	if err := os.Rename(l.target, l.source); err != nil {
		return Action{}, fmt.Errorf("move %s into %s: %w", l.target, l.source, err)
	}
	if err := os.Symlink(l.source, l.target); err != nil {
		return Action{}, fmt.Errorf("link %s: %w", l.target, err)
	}
	return Action{Op: OpAdopt, Source: l.source, Target: l.target}, nil
}

func replaceExisting(l link, opts Options) (Action, error) {
	backup := l.target + ".agentctl-backup"
	if _, err := os.Lstat(backup); err == nil {
		backup = fmt.Sprintf("%s.agentctl-backup-%s", l.target, time.Now().Format("20060102-150405"))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Action{}, fmt.Errorf("stat %s: %w", backup, err)
	}
	if opts.DryRun {
		return Action{Op: OpReplace, Source: l.source, Target: l.target, Backup: backup}, nil
	}
	if err := os.Rename(l.target, backup); err != nil {
		return Action{}, fmt.Errorf("back up %s: %w", l.target, err)
	}
	if err := os.Symlink(l.source, l.target); err != nil {
		return Action{}, fmt.Errorf("link %s: %w", l.target, err)
	}
	return Action{Op: OpReplace, Source: l.source, Target: l.target, Backup: backup}, nil
}

// seedSources creates the shared memory index and the constitution file when
// no converged link adopted them, so nothing dangles on a fresh machine.
func seedSources(opts Options) ([]Action, error) {
	seeds := []string{
		filepath.Join(opts.AgentsDir, "AGENTS.md"),
		filepath.Join(opts.AgentsDir, "memory", "MEMORY.md"),
	}
	var actions []Action
	for _, path := range seeds {
		_, err := os.Lstat(path)
		if err == nil {
			continue
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("stat %s: %w", path, err)
		}
		if opts.DryRun {
			actions = append(actions, Action{Op: OpCreate, Target: path})
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("create %s: %w", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			return nil, fmt.Errorf("create %s: %w", path, err)
		}
		actions = append(actions, Action{Op: OpCreate, Target: path})
	}
	return actions, nil
}
