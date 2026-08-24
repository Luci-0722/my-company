package modelcatalog

import "testing"

func TestSupportsReasoningEffort(t *testing.T) {
	tests := []struct {
		name  string
		model string
		want  bool
	}{
		{name: "codex", model: "openai-codex/gpt-5.4", want: true},
		{name: "openai gpt5", model: "openai/gpt-5.2", want: true},
		{name: "openai o3", model: "openai/o3-mini", want: true},
		{name: "openai o4", model: "openai/o4-mini", want: true},
		{name: "openai o1", model: "openai/o1", want: true},
		{name: "普通 openai 模型", model: "openai/gpt-4o", want: false},
		{name: "兼容供应商", model: "deepseek/deepseek-reasoner", want: false},
		{name: "未限定供应商", model: "gpt-5.2", want: false},
		{name: "空值", model: "", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SupportsReasoningEffort(tt.model); got != tt.want {
				t.Fatalf("SupportsReasoningEffort(%q) = %v, want %v", tt.model, got, tt.want)
			}
		})
	}
}
