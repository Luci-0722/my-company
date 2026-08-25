import type { WebSearchSettings } from '../../types/events';

// mergeWebSearchSaveResponse 合并服务端脱敏结果，同时保留当前页面刚提交的密钥。
export function mergeWebSearchSaveResponse(
  saved: WebSearchSettings,
  submitted: WebSearchSettings,
): WebSearchSettings {
  return {
    ...saved,
    providers: {
      tavily: {
        ...saved.providers.tavily,
        apiKey: submitted.providers.tavily.apiKey || '',
      },
      brave: {
        ...saved.providers.brave,
        apiKey: submitted.providers.brave.apiKey || '',
      },
    },
  };
}
