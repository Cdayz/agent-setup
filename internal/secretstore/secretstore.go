// Package secretstore is the OS secret-store interface behind quota token
// storage: macOS Keychain via security, Linux secret-service via secret-tool.
package secretstore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
)

var ErrUnsupported = errors.New("secretstore: no platform secret store on this OS")

type Ref struct {
	Service string
	Account string
}

type Store interface {
	Get(ctx context.Context, ref Ref) (string, error)
	Set(ctx context.Context, ref Ref, value string) error
	Delete(ctx context.Context, ref Ref) error
}

// New returns the platform secret store.
func New() (Store, error) {
	switch runtime.GOOS {
	case "darwin":
		return securityStore{run: execRunner}, nil
	case "linux":
		return secretToolStore{run: execRunner}, nil
	default:
		return nil, fmt.Errorf("%w (implemented: darwin security, linux secret-tool)", ErrUnsupported)
	}
}

type runner func(ctx context.Context, name string, args []string, stdin []byte) ([]byte, error)

func execRunner(ctx context.Context, name string, args []string, stdin []byte) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...) // #nosec G204 -- name is a fixed binary chosen by New()
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	return cmd.Output()
}
