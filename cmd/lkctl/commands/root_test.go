package commands

import (
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lakekeeper/go-lakekeeper/pkg/common"
)

func TestNewCommandRegistersSubcommands(t *testing.T) {
	t.Parallel()

	root := NewCommand()
	got := []string{}
	for _, sub := range root.Commands() {
		got = append(got, sub.Name())
	}
	sort.Strings(got)
	want := []string{"catalog", "cedar", "project", "role", "server", "task-queue", "user", "version", "warehouse", "whoami"}
	assert.Equal(t, want, got)
}

func TestNewCommandRegistersPersistentClientFlags(t *testing.T) {
	t.Parallel()

	root := NewCommand()
	for _, name := range []string{"base-url", "auth-mode", "token-url", "client-id", "client-secret", "scopes", "access-token", "k8s-token-path", "resource", "bootstrap", "debug"} {
		require.NotNil(t, root.PersistentFlags().Lookup(name), "missing persistent flag %q", name)
	}
}

// NewCommand reads the environment when it builds the flags, so this test
// sets it with t.Setenv and can't run in parallel.
func TestNewCommandReadsResourceFromEnv(t *testing.T) {
	t.Setenv(common.EnvResource, "https://lakekeeper.example.com")

	flag := NewCommand().PersistentFlags().Lookup("resource")

	require.NotNil(t, flag)
	assert.Equal(t, "https://lakekeeper.example.com", flag.Value.String())
}
