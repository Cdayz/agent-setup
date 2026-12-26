package secretstore

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func captureRunner(out []byte, err error) (runner, *[]string, *[]byte) {
	var gotArgs []string
	var gotStdin []byte
	run := func(_ context.Context, _ string, args []string, stdin []byte) ([]byte, error) {
		gotArgs = args
		gotStdin = stdin
		return out, err
	}
	return run, &gotArgs, &gotStdin
}

func TestSecurityStoreGetBuildsLookupArgsAndTrims(t *testing.T) {
	run, args, _ := captureRunner([]byte("  tok-1\n"), nil)
	store := securityStore{run: run}

	got, err := store.Get(context.Background(), Ref{Service: "agentctl", Account: "quota-token"})
	require.NoError(t, err)
	require.Equal(t, "tok-1", got)
	require.Equal(t, []string{"find-generic-password", "-s", "agentctl", "-a", "quota-token", "-w"}, *args)
}

func TestSecurityStoreSetUpdatesExistingEntry(t *testing.T) {
	run, args, _ := captureRunner(nil, nil)
	store := securityStore{run: run}

	err := store.Set(context.Background(), Ref{Service: "agentctl", Account: "quota-token"}, "tok-2")
	require.NoError(t, err)
	require.Contains(t, *args, "-U")
	require.Contains(t, *args, "tok-2")
}

func TestSecurityStoreDeleteArgs(t *testing.T) {
	run, args, _ := captureRunner(nil, nil)
	store := securityStore{run: run}

	require.NoError(t, store.Delete(context.Background(), Ref{Service: "s", Account: "a"}))
	require.Equal(t, []string{"delete-generic-password", "-s", "s", "-a", "a"}, *args)
}

func TestSecretToolStoreGetArgs(t *testing.T) {
	run, args, _ := captureRunner([]byte("tok-3"), nil)
	store := secretToolStore{run: run}

	got, err := store.Get(context.Background(), Ref{Service: "agentctl", Account: "quota-token"})
	require.NoError(t, err)
	require.True(t, strings.TrimSpace(got) == "tok-3")
	require.Equal(t, []string{"lookup", "service", "agentctl", "account", "quota-token"}, *args)
}

func TestSecretToolStoreSetPassesTokenViaStdin(t *testing.T) {
	run, args, stdin := captureRunner(nil, nil)
	store := secretToolStore{run: run}

	err := store.Set(context.Background(), Ref{Service: "agentctl", Account: "quota-token"}, "tok-4")
	require.NoError(t, err)
	require.Equal(t, []byte("tok-4"), *stdin)
	require.Contains(t, *args, "--label=agentctl")
	require.Equal(t, []string{"store", "--label=agentctl", "service", "agentctl", "account", "quota-token"}, *args)
}
