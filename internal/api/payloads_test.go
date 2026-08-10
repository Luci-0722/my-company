package api

import "testing"

func TestConversationProjectName(t *testing.T) {
	cases := []struct {
		name     string
		path     string
		expected string
	}{
		{"macos absolute path", "/Users/lucheng/Projects/nocode_go", "nocode_go"},
		{"windows absolute path", "C:\\Users\\lucheng\\Projects\\relay-claw-new\\", "relay-claw-new"},
		{"trailing slash", "/Users/lucheng/Projects/nocode_agent/", "nocode_agent"},
		{"relative path", "web/dist", "dist"},
		{"empty", "", ""},
		{"root", "/", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := conversationProjectName(tc.path); got != tc.expected {
				t.Fatalf("conversationProjectName(%q) = %q, want %q", tc.path, got, tc.expected)
			}
		})
	}
}
