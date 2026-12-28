package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dalryan/ip-enrich/internal/provider"
)

func TestListCmd_Execute(t *testing.T) {
	t.Parallel()
	root := newRootCmd(provider.NewExecutor())
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs([]string{"list"})

	if err := root.ExecuteContext(t.Context()); err != nil {
		t.Fatalf("list error = %v", err)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	sources := provider.All()
	if len(lines) != len(sources)+2 {
		t.Fatalf("line count = %d, want %d including headers", len(lines), len(sources)+2)
	}
	for i, source := range sources {
		got := strings.Join(strings.Fields(lines[i+2]), " ")
		if want := source.ID() + " " + source.Name(); got != want {
			t.Errorf("row %d = %q, want %q", i, got, want)
		}
	}
}
