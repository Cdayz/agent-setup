package setup

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// MaterializeHome syncs embedded home content (constitution, skills) into
// agentsDir when it is a plain directory; a symlink is left untouched — it
// points at a repo checkout that owns the content. Memory is never written.
func MaterializeHome(agentsDir string, files fs.FS) ([]Action, error) {
	if files == nil {
		return nil, nil
	}
	if info, err := os.Lstat(agentsDir); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return nil, nil
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	var actions []Action
	walkErr := fs.WalkDir(files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		action, err := writeEmbeddedFile(agentsDir, files, path)
		if err != nil {
			return err
		}
		actions = append(actions, action)
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	return actions, nil
}

func writeEmbeddedFile(agentsDir string, files fs.FS, path string) (Action, error) {
	target := filepath.Join(agentsDir, filepath.FromSlash(path))
	if _, err := os.Lstat(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Action{}, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return Action{}, err
	}
	content, err := fs.ReadFile(files, path)
	if err != nil {
		return Action{}, err
	}
	if err := os.WriteFile(target, content, 0o600); err != nil {
		return Action{}, err
	}
	return Action{Op: OpSync, Target: target}, nil
}
