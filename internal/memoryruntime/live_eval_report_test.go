package memoryruntime

import (
	"path/filepath"
	"testing"
)

func TestMemoryRuntimeLiveEvalReportPathResolvesFromRepositoryRoot(t *testing.T) {
	got := memoryRuntimeLiveEvalReportPath("docs/memory-evaluation/live.md")
	want := filepath.Join(memoryRuntimeRepositoryRoot(), "docs", "memory-evaluation", "live.md")
	if got != want {
		t.Fatalf("report path = %q, want %q", got, want)
	}
}
