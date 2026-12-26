package secretstore

import (
	"context"
	"fmt"
	"strings"
)

type secretToolStore struct {
	run runner
}

func (s secretToolStore) Get(ctx context.Context, ref Ref) (string, error) {
	args := []string{"lookup", "service", ref.Service, "account", ref.Account}
	out, err := s.run(ctx, "secret-tool", args, nil)
	if err != nil {
		return "", fmt.Errorf("keychain get %s/%s: %w", ref.Service, ref.Account, err)
	}
	return strings.TrimSpace(string(out)), nil
}

func (s secretToolStore) Set(ctx context.Context, ref Ref, value string) error {
	args := []string{"store", "--label=agentctl", "service", ref.Service, "account", ref.Account}
	if _, err := s.run(ctx, "secret-tool", args, []byte(value)); err != nil {
		return fmt.Errorf("keychain set %s/%s: %w", ref.Service, ref.Account, err)
	}
	return nil
}

func (s secretToolStore) Delete(ctx context.Context, ref Ref) error {
	args := []string{"clear", "service", ref.Service, "account", ref.Account}
	if _, err := s.run(ctx, "secret-tool", args, nil); err != nil {
		return fmt.Errorf("keychain delete %s/%s: %w", ref.Service, ref.Account, err)
	}
	return nil
}
