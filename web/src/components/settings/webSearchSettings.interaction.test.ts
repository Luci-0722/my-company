import type { WebSearchSettings } from '../../types/events';
import { mergeWebSearchSaveResponse } from './webSearchSettings';

const submitted: WebSearchSettings = {
  provider: 'brave',
  maxResults: 5,
  providers: {
    tavily: { apiKey: '', apiKeyConfigured: true, searchDepth: 'basic' },
    brave: { apiKey: 'brave-complete-key', apiKeyConfigured: true },
  },
};

const saved: WebSearchSettings = {
  provider: 'brave',
  maxResults: 5,
  providers: {
    tavily: { apiKeyConfigured: true, searchDepth: 'basic' },
    brave: { apiKeyConfigured: true },
  },
};

const merged = mergeWebSearchSaveResponse(saved, submitted);
if (merged.providers.brave.apiKey !== 'brave-complete-key') {
  throw new Error('保存响应脱敏后仍应保留当前页面刚提交的完整密钥');
}
if (merged.providers.tavily.apiKey !== '') {
  throw new Error('没有在当前页面输入的密钥不应被虚构');
}
if (!merged.providers.brave.apiKeyConfigured) {
  throw new Error('合并保存响应时应保留服务端的已配置状态');
}
