package claude

import (
	"slices"
	"testing"
)

func TestToolEnvTakesOutTheSessionVariables(t *testing.T) {
	base := []string{
		"PATH=/usr/bin",
		"CLAUDECODE=1",
		"CLAUDE_CODE_SESSION_ID=parent",
		"CLAUDE_CODE_MESSAGING_TOKEN=secret",
		"CLAUDE_CODE_USE_BEDROCK=1",
		"HOME=/home/a",
	}
	got := toolEnv(base, []string{"SLICEFLOW_AGENT=3"})

	want := []string{
		"PATH=/usr/bin",
		"CLAUDE_CODE_USE_BEDROCK=1",
		"HOME=/home/a",
		"SLICEFLOW_AGENT=3",
	}
	if !slices.Equal(got, want) {
		t.Errorf("toolEnv = %q, want %q", got, want)
	}
}

func TestToolEnvPutsAddedLast(t *testing.T) {
	got := toolEnv([]string{"A=base"}, []string{"A=added"})

	want := []string{"A=base", "A=added"}
	if !slices.Equal(got, want) {
		t.Errorf("toolEnv = %q, want %q", got, want)
	}
}
