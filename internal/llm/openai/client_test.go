package openai

import "testing"

func TestChatCompletionsURLUsesConfiguredBaseURL(t *testing.T) {
	tests := []struct {
		name string
		base string
		want string
	}{
		{name: "default", base: "", want: "https://api.openai.com/v1/chat/completions"},
		{name: "deepseek", base: "https://api.deepseek.com/v1", want: "https://api.deepseek.com/v1/chat/completions"},
		{name: "zhipu", base: "https://open.bigmodel.cn/api/coding/paas/v4", want: "https://open.bigmodel.cn/api/coding/paas/v4/chat/completions"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Client{BaseURL: tt.base}).chatCompletionsURL(); got != tt.want {
				t.Fatalf("url = %q, want %q", got, tt.want)
			}
		})
	}
}
