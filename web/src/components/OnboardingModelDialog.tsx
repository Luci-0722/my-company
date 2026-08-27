import { FormEvent, useEffect, useRef, useState } from 'react';
import { fetchModelOptions, loadModelSettings, saveModelSettings } from '../api/client';
import type { ModelOption, ModelSettings, ModelType, ProviderSettings } from '../types/events';
import { splitModelName, unqualifyModelName } from './settings/settingsHelpers';

type Props = {
  open: boolean;
  onCancel: () => void;
  onSaved: (settings: ModelSettings) => void;
};

function configuredProviders(settings: ModelSettings): ProviderSettings[] {
  if (settings.providers.length > 0) {
    return settings.providers;
  }
  return [{
    name: settings.providerName || 'custom',
    baseUrl: settings.baseUrl,
    apiKey: settings.apiKey || '',
    models: settings.model ? [settings.model] : [],
    modelTypes: {},
    apiKeyConfigured: settings.apiKeyConfigured,
    enabled: true,
  }];
}

export function OnboardingModelDialog({ open, onCancel, onSaved }: Props) {
  const [providerName, setProviderName] = useState('custom');
  const [baseUrl, setBaseUrl] = useState('');
  const [apiKey, setApiKey] = useState('');
  const [model, setModel] = useState('');
  const [models, setModels] = useState<ModelOption[]>([]);
  const [providerModels, setProviderModels] = useState<string[]>([]);
  const [providerModelTypes, setProviderModelTypes] = useState<Record<string, ModelType>>({});
  const [modelType, setModelType] = useState<ModelType>('text');
  const [modelMenuOpen, setModelMenuOpen] = useState(false);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [showApiKey, setShowApiKey] = useState(false);
  const [apiKeyConfigured, setApiKeyConfigured] = useState(false);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const pickerRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!open) {
      return;
    }
    setError('');
    setMessage('');
    setModelMenuOpen(false);
    loadModelSettings()
      .then((settings) => {
        const providers = configuredProviders(settings);
        const active = providers.find((provider) => provider.enabled) ?? providers[0];
        const defaultParts = splitModelName(settings.defaultModel);
        setProviderName(active?.name || defaultParts.providerName || 'custom');
        setBaseUrl(active?.baseUrl || settings.baseUrl || '');
        setApiKey('');
        setApiKeyConfigured(Boolean(active?.apiKeyConfigured || settings.apiKeyConfigured));
        setShowApiKey(false);
        setModel(defaultParts.modelName || settings.model || active?.models?.[0] || '');
        const selectedModel = defaultParts.modelName || settings.model || active?.models?.[0] || '';
        setProviderModelTypes(active?.modelTypes || {});
        setModelType(active?.modelTypes?.[selectedModel] === 'multimodal' ? 'multimodal' : 'text');
        setProviderModels(active?.models || []);
        setModels((active?.models || []).map((item) => ({ id: item, display_name: item })));
      })
      .catch((caught) => setError(caught instanceof Error ? caught.message : String(caught)));
  }, [open]);

  useEffect(() => {
    function closeModelMenu(event: MouseEvent) {
      if (!pickerRef.current?.contains(event.target as Node)) {
        setModelMenuOpen(false);
      }
    }
    document.addEventListener('mousedown', closeModelMenu);
    return () => document.removeEventListener('mousedown', closeModelMenu);
  }, []);

  if (!open) {
    return null;
  }

  const selectedModel = model.trim();
  const canSave = providerName.trim().length > 0
    && baseUrl.trim().length > 0
    && selectedModel.length > 0
    && (apiKey.trim().length > 0 || apiKeyConfigured);

  async function fetchModels() {
    setLoading(true);
    setError('');
    setMessage('');
    try {
      const next = await fetchModelOptions(providerName.trim(), baseUrl.trim(), apiKey.trim());
      setModels(next);
      setModelMenuOpen(next.length > 0);
      if (next.length > 0 && !next.some((item) => item.id === selectedModel)) {
        setModel(next[0].id);
        setModelType(providerModelTypes[next[0].id] === 'multimodal' ? 'multimodal' : 'text');
      }
      setMessage(`已拉取 ${next.length} 个模型，请选择默认模型。`);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setLoading(false);
    }
  }

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!canSave) {
      setError('请填写 Provider、Base URL、API Key，并选择一个模型。');
      return;
    }
    setSaving(true);
    setError('');
    setMessage('');
    try {
      const cleanedProviderName = providerName.trim();
      const cleanedModel = unqualifyModelName(cleanedProviderName, selectedModel);
      const nextModels = providerModels.includes(cleanedModel) ? providerModels : [...providerModels, cleanedModel];
      const nextProvider: ProviderSettings = {
        name: cleanedProviderName,
        baseUrl: baseUrl.trim(),
        apiKey: apiKey.trim(),
        models: nextModels,
        modelTypes: { ...providerModelTypes, [cleanedModel]: modelType },
        apiKeyConfigured: apiKeyConfigured || apiKey.trim().length > 0,
        enabled: true,
      };
      const settings = await saveModelSettings(
        cleanedProviderName,
        cleanedProviderName,
        nextProvider.baseUrl,
        nextProvider.apiKey,
        cleanedModel,
        `${cleanedProviderName}/${cleanedModel}`,
        '',
        nextModels,
        [nextProvider],
      );
      onSaved(settings);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="modal-backdrop onboarding-model-backdrop" role="presentation" onMouseDown={onCancel}>
      <form
        className="onboarding-model-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="onboarding-model-title"
        onMouseDown={(event) => event.stopPropagation()}
        onSubmit={submit}
      >
        <div className="dialog-header">
          <h2 id="onboarding-model-title">配置默认模型</h2>
          <button className="dialog-close" type="button" onClick={onCancel} aria-label="关闭">
            ×
          </button>
        </div>
        <div className="dialog-body onboarding-model-body">
          <p>董事长助理需要一个默认模型。这里会直接保存为全局默认配置。</p>
          <label>
            <span>Provider</span>
            <input value={providerName} onChange={(event) => setProviderName(event.target.value)} placeholder="openai" autoComplete="off" required />
          </label>
          <label>
            <span>Base URL</span>
            <input value={baseUrl} onChange={(event) => setBaseUrl(event.target.value)} placeholder="https://api.openai.com/v1" autoComplete="url" required />
          </label>
          <label>
            <span>API Key</span>
            <div className="onboarding-secret-input">
              <input
                value={apiKey}
                onChange={(event) => setApiKey(event.target.value)}
                placeholder={apiKeyConfigured ? '已保存，可留空不改' : '输入 API Key'}
                autoComplete="current-password"
                type={showApiKey ? 'text' : 'password'}
              />
              <button type="button" onClick={() => setShowApiKey((current) => !current)}>
                {showApiKey ? '隐藏' : '显示'}
              </button>
            </div>
          </label>
          <div className="onboarding-model-picker">
            <button className="secondary-button" type="button" onClick={fetchModels} disabled={loading || !baseUrl.trim() || !providerName.trim()}>
              {loading ? '拉取中...' : '拉取模型'}
            </button>
            <label>
              <span>Model</span>
              <div className="onboarding-model-combobox" ref={pickerRef}>
                <input
                  value={model}
                  onChange={(event) => {
                    setModel(event.target.value);
                    setModelType(providerModelTypes[event.target.value] === 'multimodal' ? 'multimodal' : 'text');
                  }}
                  onFocus={() => setModelMenuOpen(models.length > 0)}
                  placeholder={models.length > 0 ? '选择或输入模型名称' : '先拉取或手动输入模型'}
                  autoComplete="off"
                  required
                />
                {modelMenuOpen && models.length > 0 && (
                  <div className="onboarding-model-menu" role="listbox">
                    {models.map((item) => (
                      <button
                        className={item.id === model ? 'onboarding-model-option active' : 'onboarding-model-option'}
                        type="button"
                        key={item.id}
                        onClick={() => {
                          setModel(item.id);
                          setModelType(providerModelTypes[item.id] === 'multimodal' ? 'multimodal' : 'text');
                          setModelMenuOpen(false);
                        }}
                        role="option"
                        aria-selected={item.id === model}
                      >
                        <strong>{item.id}</strong>
                        {item.display_name && item.display_name !== item.id && <span>{item.display_name}</span>}
                      </button>
                    ))}
                  </div>
                )}
              </div>
            </label>
          </div>
          <label className="model-multimodal-toggle onboarding-model-multimodal">
            <input
              type="checkbox"
              role="switch"
              checked={modelType === 'multimodal'}
              onChange={(event) => setModelType(event.target.checked ? 'multimodal' : 'text')}
            />
            <span className="model-multimodal-track" aria-hidden="true"><span /></span>
            <span>多模态模型</span>
          </label>
          {message && <div className="dialog-message">{message}</div>}
          {error && <div className="dialog-error">{error}</div>}
        </div>
        <div className="dialog-actions">
          <button className="secondary-button" type="button" onClick={onCancel}>取消</button>
          <button className="primary-button" type="submit" disabled={!canSave || saving}>
            {saving ? '保存中...' : '保存并继续'}
          </button>
        </div>
      </form>
    </div>
  );
}
