package setup

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/home"
)

func TestRunLinksSkillsAndConstitutionIntoClaudeDir(t *testing.T) {
	dirs := newDirs(t)
	opts := options(dirs)
	opts.HomeFiles = home.Files

	_, err := Run(opts)
	require.NoError(t, err)

	assertSymlink(t, filepath.Join(dirs.claude, "skills"), filepath.Join(dirs.agents, "skills"))
	assertSymlink(t, filepath.Join(dirs.claude, "CLAUDE.md"), filepath.Join(dirs.agents, "AGENTS.md"))

	for _, name := range []string{"general-code-style", "go-code-style"} {
		path := filepath.Join("skills", name, "SKILL.md")
		want, err := home.Files.ReadFile(filepath.ToSlash(path))
		require.NoError(t, err)

		got, err := os.ReadFile(filepath.Join(dirs.claude, path))
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
}

func TestRunAdoptsExistingClaudeSkillsIntoCanonical(t *testing.T) {
	dirs := newDirs(t)
	writeFile(t, filepath.Join(dirs.claude, "skills", "old-skill", "SKILL.md"), "old")

	_, err := Run(options(dirs))
	require.NoError(t, err)

	assertSymlink(t, filepath.Join(dirs.claude, "skills"), filepath.Join(dirs.agents, "skills"))
	content, err := os.ReadFile(filepath.Join(dirs.agents, "skills", "old-skill", "SKILL.md"))
	require.NoError(t, err)
	require.Equal(t, "old", string(content))
}

func TestRunAdoptsExistingGlobalClaudeMDAsConstitution(t *testing.T) {
	dirs := newDirs(t)
	writeFile(t, filepath.Join(dirs.claude, "CLAUDE.md"), "global rules")

	_, err := Run(options(dirs))
	require.NoError(t, err)

	assertSymlink(t, filepath.Join(dirs.claude, "CLAUDE.md"), filepath.Join(dirs.agents, "AGENTS.md"))
	content, err := os.ReadFile(filepath.Join(dirs.agents, "AGENTS.md"))
	require.NoError(t, err)
	require.Equal(t, "global rules", string(content))
}

func TestRunSkipsForeignTargetsAndReportsErrForeignEntry(t *testing.T) {
	dirs := newDirs(t)
	writeFile(t, filepath.Join(dirs.agents, "skills", "SKILL.md"), "canonical")
	writeFile(t, filepath.Join(dirs.claude, "skills", "SKILL.md"), "foreign")

	_, err := Run(options(dirs))
	require.ErrorIs(t, err, ErrForeignEntry)

	info, err := os.Lstat(filepath.Join(dirs.claude, "skills"))
	require.NoError(t, err)
	require.Zero(t, info.Mode()&os.ModeSymlink, "foreign dir must stay a real dir")
}

func TestRunForceReplacesForeignTargetAndBacksItUp(t *testing.T) {
	dirs := newDirs(t)
	writeFile(t, filepath.Join(dirs.agents, "skills", "SKILL.md"), "canonical")
	writeFile(t, filepath.Join(dirs.claude, "skills", "SKILL.md"), "foreign")

	opts := options(dirs)
	opts.Force = true
	_, err := Run(opts)
	require.NoError(t, err)

	assertSymlink(t, filepath.Join(dirs.claude, "skills"), filepath.Join(dirs.agents, "skills"))
	content, err := os.ReadFile(filepath.Join(dirs.claude, "skills.agentctl-backup", "SKILL.md"))
	require.NoError(t, err)
	require.Equal(t, "foreign", string(content))
}

func TestRunRelinksStaleSkillsSymlink(t *testing.T) {
	dirs := newDirs(t)
	writeFile(t, filepath.Join(dirs.agents, "skills", "SKILL.md"), "canonical")
	writeFile(t, filepath.Join(dirs.home, "elsewhere", "SKILL.md"), "elsewhere")
	require.NoError(t, os.Symlink(filepath.Join(dirs.home, "elsewhere"), filepath.Join(dirs.claude, "skills")))

	_, err := Run(options(dirs))
	require.NoError(t, err)

	assertSymlink(t, filepath.Join(dirs.claude, "skills"), filepath.Join(dirs.agents, "skills"))
}

func TestRunReportsUnchangedForCorrectSymlinks(t *testing.T) {
	dirs := newDirs(t)
	writeFile(t, filepath.Join(dirs.agents, "skills", "SKILL.md"), "canonical")
	writeFile(t, filepath.Join(dirs.agents, "AGENTS.md"), "rules")
	require.NoError(t, os.Symlink(filepath.Join(dirs.agents, "skills"), filepath.Join(dirs.claude, "skills")))
	require.NoError(t, os.Symlink(filepath.Join(dirs.agents, "AGENTS.md"), filepath.Join(dirs.claude, "CLAUDE.md")))

	actions, err := Run(options(dirs))
	require.NoError(t, err)

	ops := make(map[string]ActionOp, len(actions))
	for _, a := range actions {
		ops[a.Target] = a.Op
	}
	require.Equal(t, OpUnchanged, ops[filepath.Join(dirs.claude, "skills")])
	require.Equal(t, OpUnchanged, ops[filepath.Join(dirs.claude, "CLAUDE.md")])
}

func TestRunSecondRunReportsUnchanged(t *testing.T) {
	dirs := newDirs(t)
	writeFile(t, filepath.Join(dirs.agents, "AGENTS.md"), "rules")

	_, err := Run(options(dirs))
	require.NoError(t, err)
	actions, err := Run(options(dirs))
	require.NoError(t, err)

	for _, a := range actions {
		require.Equal(t, OpUnchanged, a.Op, "second run must change nothing: %+v", a)
	}
}

func TestRunMaterializesEmbeddedHomeOnFreshMachine(t *testing.T) {
	dirs := newDirs(t)
	embedded := fstest.MapFS{
		"AGENTS.md":            &fstest.MapFile{Data: []byte("embedded rules")},
		"skills/pack/SKILL.md": &fstest.MapFile{Data: []byte("embedded skill")},
	}
	require.NoError(t, os.MkdirAll(filepath.Join(dirs.agents, "memory"), 0o755))
	writeFile(t, filepath.Join(dirs.agents, "memory", "private.md"), "private")

	opts := options(dirs)
	opts.HomeFiles = embedded
	_, err := Run(opts)
	require.NoError(t, err)

	content, err := os.ReadFile(filepath.Join(dirs.agents, "AGENTS.md"))
	require.NoError(t, err)
	require.Equal(t, "embedded rules", string(content))
	skill, err := os.ReadFile(filepath.Join(dirs.agents, "skills", "pack", "SKILL.md"))
	require.NoError(t, err)
	require.Equal(t, "embedded skill", string(skill))

	assertSymlink(t, filepath.Join(dirs.claude, "skills"), filepath.Join(dirs.agents, "skills"))
	private, err := os.ReadFile(filepath.Join(dirs.agents, "memory", "private.md"))
	require.NoError(t, err)
	require.Equal(t, "private", string(private), "materialize must never touch memory")
}

func TestRunSkipsMaterializeWhenAgentsDirIsSymlink(t *testing.T) {
	dirs := newDirs(t)
	checkout := filepath.Join(dirs.home, "checkout")
	writeFile(t, filepath.Join(checkout, "AGENTS.md"), "repo rules")
	require.NoError(t, os.Remove(dirs.agents), "newDirs pre-creates agents; the symlink replaces it")
	require.NoError(t, os.Symlink(checkout, dirs.agents))

	embedded := fstest.MapFS{
		"AGENTS.md": &fstest.MapFile{Data: []byte("embedded rules")},
	}
	opts := options(dirs)
	opts.HomeFiles = embedded
	_, err := Run(opts)
	require.NoError(t, err)

	content, err := os.ReadFile(filepath.Join(checkout, "AGENTS.md"))
	require.NoError(t, err)
	require.Equal(t, "repo rules", string(content), "repo checkout must stay untouched")
}

func TestRunWiresExistingProjectMemoryDirs(t *testing.T) {
	dirs := newDirs(t)
	writeFile(t, filepath.Join(dirs.claude, "projects", "-home-repo-a", "memory", "MEMORY.md"), "project a memory")
	writeFile(t, filepath.Join(dirs.claude, "projects", "-home-repo-b", "memory", "MEMORY.md"), "project b memory")
	require.NoError(t, os.MkdirAll(filepath.Join(dirs.claude, "projects", "-home-bare"), 0o755))

	_, err := Run(options(dirs))
	require.NoError(t, err)

	for _, slug := range []string{"-home-repo-a", "-home-repo-b"} {
		assertSymlink(t,
			filepath.Join(dirs.claude, "projects", slug, "memory"),
			filepath.Join(dirs.agents, "memory", slug),
		)
	}
	content, err := os.ReadFile(filepath.Join(dirs.agents, "memory", "-home-repo-a", "MEMORY.md"))
	require.NoError(t, err)
	require.Equal(t, "project a memory", string(content))

	_, err = os.Stat(filepath.Join(dirs.agents, "memory", "-home-bare"))
	require.ErrorIs(t, err, os.ErrNotExist, "project without a memory dir must stay unwired")
}

func TestRunSeedsEmptyConstitutionAndMemoryIndex(t *testing.T) {
	dirs := newDirs(t)

	actions, err := Run(options(dirs))
	require.NoError(t, err)

	var created []string
	for _, a := range actions {
		if a.Op == OpCreate {
			created = append(created, a.Target)
		}
	}
	require.ElementsMatch(t, []string{
		filepath.Join(dirs.agents, "AGENTS.md"),
		filepath.Join(dirs.agents, "memory", "MEMORY.md"),
	}, created)

	for _, path := range created {
		content, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Empty(t, string(content))
	}
}

func TestRunDryRunLeavesFilesystemUntouched(t *testing.T) {
	dirs := newDirs(t)
	writeFile(t, filepath.Join(dirs.claude, "skills", "SKILL.md"), "foreign")
	writeFile(t, filepath.Join(dirs.claude, "projects", "-home-repo-a", "memory", "MEMORY.md"), "memory")

	opts := options(dirs)
	opts.DryRun = true
	actions, err := Run(opts)
	require.NoError(t, err)
	require.NotEmpty(t, actions)

	info, err := os.Lstat(filepath.Join(dirs.claude, "skills"))
	require.NoError(t, err)
	require.Zero(t, info.Mode()&os.ModeSymlink, "dry run must not convert foreign dirs")
	_, err = os.Stat(filepath.Join(dirs.agents, "AGENTS.md"))
	require.ErrorIs(t, err, os.ErrNotExist, "dry run must not seed files")
	_, err = os.Stat(filepath.Join(dirs.agents, "memory", "-home-repo-a"))
	require.ErrorIs(t, err, os.ErrNotExist, "dry run must not adopt memory dirs")
}

type testDirs struct {
	home   string
	agents string
	claude string
}

func newDirs(t *testing.T) testDirs {
	t.Helper()
	home := t.TempDir()
	agents := filepath.Join(home, "agents")
	claude := filepath.Join(home, "claude")
	require.NoError(t, os.MkdirAll(agents, 0o755))
	require.NoError(t, os.MkdirAll(claude, 0o755))
	return testDirs{
		home:   home,
		agents: agents,
		claude: claude,
	}
}

func options(dirs testDirs) Options {
	return Options{AgentsDir: dirs.agents, ClaudeDir: dirs.claude}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func assertSymlink(t *testing.T, linkPath, wantTarget string) {
	t.Helper()
	info, err := os.Lstat(linkPath)
	require.NoError(t, err)
	require.NotZero(t, info.Mode()&os.ModeSymlink, "%s must be a symlink", linkPath)
	got, err := os.Readlink(linkPath)
	require.NoError(t, err)
	require.Equal(t, wantTarget, got)
}
