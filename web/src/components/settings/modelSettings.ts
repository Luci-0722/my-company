import type { ModelType, ProviderSettings } from '../../types/events';

export function normalizeModelType(value: ModelType | string | undefined): ModelType {
  return value === 'multimodal' ? 'multimodal' : 'text';
}

export function modelTypesForModels(models: string[], modelTypes?: Record<string, ModelType>): Record<string, ModelType> {
  return Object.fromEntries(models.map((model) => [model, normalizeModelType(modelTypes?.[model])]));
}

export function normalizeProviderModelTypes(provider: ProviderSettings): ProviderSettings {
  const models = provider.models || [];
  return {
    name: provider.name,
    authType: provider.authType || undefined,
    baseUrl: provider.baseUrl,
    apiKey: provider.apiKey || '',
    models,
    modelTypes: modelTypesForModels(models, provider.modelTypes),
    apiKeyConfigured: Boolean(provider.apiKeyConfigured || provider.apiKey),
    enabled: Boolean(provider.enabled),
  };
}

export function modelSettingsSnapshot(value: {
  providers: ProviderSettings[];
  defaultModel: string;
  defaultReasoningEffort: string;
  temperature: number;
  maxOutputTokens: number;
}) {
  return JSON.stringify({
    providers: value.providers.map(normalizeProviderModelTypes),
    defaultModel: value.defaultModel,
    defaultReasoningEffort: value.defaultReasoningEffort,
    temperature: value.temperature,
    maxOutputTokens: value.maxOutputTokens,
  });
}
