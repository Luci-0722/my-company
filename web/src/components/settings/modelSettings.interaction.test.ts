import type { ProviderSettings } from '../../types/events';
import { modelSettingsSnapshot } from './modelSettings';

const providerBase: Omit<ProviderSettings, 'modelTypes'> = {
  name: 'glm',
  baseUrl: 'https://example.test/v1',
  apiKey: '',
  models: ['vision-model', 'text-model'],
  apiKeyConfigured: true,
  enabled: true,
};

const backendSnapshot = modelSettingsSnapshot({
  providers: [{ ...providerBase, modelTypes: { 'text-model': 'text', 'vision-model': 'multimodal' } }],
  defaultModel: 'glm/vision-model',
  defaultReasoningEffort: '',
  temperature: 0.7,
  maxOutputTokens: 16384,
});
const frontendSnapshot = modelSettingsSnapshot({
  providers: [{ ...providerBase, modelTypes: { 'vision-model': 'multimodal', 'text-model': 'text' } }],
  defaultModel: 'glm/vision-model',
  defaultReasoningEffort: '',
  temperature: 0.7,
  maxOutputTokens: 16384,
});

if (backendSnapshot !== frontendSnapshot) {
  throw new Error('模型类型键顺序不同时，保存快照仍应保持一致');
}

const missingTypesSnapshot = modelSettingsSnapshot({
  providers: [{ ...providerBase, modelTypes: undefined }],
  defaultModel: 'glm/vision-model',
  defaultReasoningEffort: '',
  temperature: 0.7,
  maxOutputTokens: 16384,
});
const defaultTextSnapshot = modelSettingsSnapshot({
  providers: [{ ...providerBase, modelTypes: { 'vision-model': 'text', 'text-model': 'text' } }],
  defaultModel: 'glm/vision-model',
  defaultReasoningEffort: '',
  temperature: 0.7,
  maxOutputTokens: 16384,
});

if (missingTypesSnapshot !== defaultTextSnapshot) {
  throw new Error('旧响应缺少模型类型时，应稳定按文本类型处理');
}

const reorderedProviderSnapshot = modelSettingsSnapshot({
  providers: [{
    enabled: true,
    apiKeyConfigured: true,
    models: ['vision-model', 'text-model'],
    apiKey: '',
    baseUrl: 'https://example.test/v1',
    name: 'glm',
    modelTypes: { 'text-model': 'text', 'vision-model': 'multimodal' },
  }],
  defaultModel: 'glm/vision-model',
  defaultReasoningEffort: '',
  temperature: 0.7,
  maxOutputTokens: 16384,
});

if (reorderedProviderSnapshot !== backendSnapshot) {
  throw new Error('Provider 字段顺序不同时，保存快照仍应保持一致');
}
