import { useEffect, useState } from 'react';
import type { TextToSpeechSettings } from '../types/events';
import { officeSpeechSettingsWithEnabled, officeSpeechToggleAriaLabel } from '../utils/officeSpeechSettings';

type Props = {
  loadSettings: () => Promise<TextToSpeechSettings>;
  saveSettings: (settings: TextToSpeechSettings) => Promise<TextToSpeechSettings>;
  onDisabled?: () => void;
  onError?: (message: string) => void;
};

export function OfficeSpeechToggle({ loadSettings, saveSettings, onDisabled, onError }: Props) {
  const [settings, setSettings] = useState<TextToSpeechSettings | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    let active = true;
    setLoading(true);
    loadSettings()
      .then((loaded) => {
        if (active) setSettings(loaded);
      })
      .catch(() => undefined)
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [loadSettings]);

  const enabled = settings?.enabled ?? false;
  const busy = loading || saving;
  const label = loading ? '正在读取秘书语音播报设置' : officeSpeechToggleAriaLabel(enabled, saving);

  async function toggleSpeech() {
    if (busy) return;
    let current = settings;
    if (!current) {
      setLoading(true);
      try {
        current = await loadSettings();
        setSettings(current);
      } catch {
        onError?.('语音播报开关暂时无法读取，请稍后再试。');
        return;
      } finally {
        setLoading(false);
      }
    }

    const next = officeSpeechSettingsWithEnabled(current, !current.enabled);
    setSettings(next);
    if (!next.enabled) {
      onDisabled?.();
    }
    setSaving(true);
    try {
      setSettings(await saveSettings(next));
    } catch {
      setSettings(current);
      onError?.('语音播报开关暂时保存失败，请稍后再试。');
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className={[
      'office-speech-control',
      enabled ? 'is-enabled' : 'is-disabled',
      busy ? 'is-busy' : '',
    ].filter(Boolean).join(' ')}>
      <button
        type="button"
        className="office-speech-toggle"
        aria-pressed={enabled}
        aria-label={label}
        title={label}
        disabled={busy}
        onClick={toggleSpeech}
      >
        <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
          <path className="office-speech-speaker" d="M4 9h4l5-4v14l-5-4H4z" />
          {enabled ? (
            <>
              <path className="office-speech-wave" d="M16 8.2a5 5 0 0 1 0 7.6" />
              <path className="office-speech-wave is-outer" d="M18.7 5.8a8.6 8.6 0 0 1 0 12.4" />
            </>
          ) : (
            <path className="office-speech-slash" d="M17.5 8.5 22 13m0-4.5L17.5 13" />
          )}
        </svg>
      </button>
    </div>
  );
}
