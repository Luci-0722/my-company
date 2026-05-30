package groups

import (
	"testing"

	"nocode_go/internal/domain"
)

func TestNextGroupIDFromUsed(t *testing.T) {
	id, err := NextGroupIDFromUsed(map[domain.ID]bool{"G0001": true})
	if err != nil {
		t.Fatal(err)
	}
	if id != "G0002" {
		t.Fatalf("id = %s, want G0002", id)
	}
}

func TestIsGroupID(t *testing.T) {
	for _, value := range []string{"G0001", "g9999"} {
		if !IsGroupID(value) {
			t.Fatalf("IsGroupID(%q) = false, want true", value)
		}
	}
	for _, value := range []string{"0001", "G001", "group:conv-1"} {
		if IsGroupID(value) {
			t.Fatalf("IsGroupID(%q) = true, want false", value)
		}
	}
}
