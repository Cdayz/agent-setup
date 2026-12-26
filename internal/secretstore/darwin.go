package secretstore

import (
	"context"
	"fmt"
	"strings"
)

type securityStore struct {
	run runner
}

func (s securityStore) Get(ctx context.Context, ref Ref) (string, error) {
	args := []string{"find-generic-password", "-s", ref.Service, "-a", ref.Account, "-w"}
	out, err := s.run(ctx, "security", args, nil)
	if err != nil {
		return "", fmt.Errorf("keychain get %s/%s: %w", ref.Service, ref.Account, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// Set passes -U so an existing entry is updated instead of erroring; the
// secret goes through argv because security offers no stdin mode for -w.
func (s securityStore) Set(ctx context.Context, ref Ref, value string) error {
	args := []string{"add-generic-password", "-U", "-s", ref.Service, "-a", ref.Account, "-w", value}
	if _, err := s.run(ctx, "security", args, nil); err != nil {
		return fmt.Errorf("keychain set %s/%s: %w", ref.Service, ref.Account, err)
	}
	return nil
}

func (s securityStore) Delete(ctx context.Context, ref Ref) error {
	args := []string{"delete-generic-password", "-s", ref.Service, "-a", ref.Account}
	if _, err := s.run(ctx, "security", args, nil); err != nil {
		return fmt.Errorf("keychain delete %s/%s: %w", ref.Service, ref.Account, err)
	}
	return nil
}
