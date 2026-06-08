package desktoppet

import (
	"path/filepath"
	"testing"
)

func TestCandidateExecutablePathsPreferMainBinaryDirectory(t *testing.T) {
	paths := CandidateExecutablePaths(
		filepath.Join("dist", "darwin-arm64", "nocode"),
		"/repo",
		"darwin",
		"arm64",
	)
	want := filepath.Join("dist", "darwin-arm64", "nocode-pet")
	if len(paths) == 0 || paths[0] != want {
		t.Fatalf("paths = %#v, want first %q", paths, want)
	}
}

func TestCandidateExecutablePathsUseWindowsSuffix(t *testing.T) {
	paths := CandidateExecutablePaths(
		filepath.Join("dist", "windows-amd64", "nocode.exe"),
		"/repo",
		"windows",
		"amd64",
	)
	want := filepath.Join("dist", "windows-amd64", "nocode-pet.exe")
	if len(paths) == 0 || paths[0] != want {
		t.Fatalf("paths = %#v, want first %q", paths, want)
	}
}
