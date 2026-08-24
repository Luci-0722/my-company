package modelcatalog

import "strings"

// SupportsReasoningEffort 判断指定 provider/model 是否支持标准 reasoning_effort 参数。
// 当前仅对项目已实现参数映射且已知支持的 OpenAI 推理模型与 ChatGPT Codex 模型开放；
// 其他 OpenAI 兼容供应商保持保守关闭，避免把不兼容参数发送给供应商。
func SupportsReasoningEffort(modelName string) bool {
	providerName, modelID := splitQualifiedModelName(modelName)
	providerName = strings.ToLower(providerName)
	modelID = strings.ToLower(modelID)
	if providerName == "openai-codex" {
		return modelID != ""
	}
	if providerName != "openai" || modelID == "" {
		return false
	}
	for _, prefix := range []string{"o1", "o3", "o4", "gpt-5"} {
		if modelID == prefix || strings.HasPrefix(modelID, prefix+"-") || strings.HasPrefix(modelID, prefix+".") {
			return true
		}
	}
	return false
}

func splitQualifiedModelName(value string) (string, string) {
	parts := strings.SplitN(strings.TrimSpace(value), "/", 2)
	if len(parts) != 2 {
		return "", ""
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
}
