import { useEffect, useState } from 'react';
import type { TextToSpeechPlaybackMode, TextToSpeechSettings, TextToSpeechVoiceInputMode, TextToSpeechVoiceSendMode } from '../types/events';
import { officeSpeechSettingsWithEnabled, officeSpeechSettingsWithVoiceInputMode, officeSpeechSettingsWithVoiceSendMode, officeSpeechVoiceInputModeLabel, officeSpeechVoiceSendModeLabel } from '../utils/officeSpeechSettings';

type Props = {
  settings?: TextToSpeechSettings | null;
  loadSettings: () => Promise<TextToSpeechSettings>;
  saveSettings: (settings: TextToSpeechSettings) => Promise<TextToSpeechSettings>;
  onDisabled?: () => void;
  onError?: (message: string) => void;
  variant?: 'floating' | 'toolbar';
  labelText?: string;
  enabledCopy?: string;
};

export function OfficeSpeechToggle({
  settings: externalSettings,
  loadSettings,
  saveSettings,
  onDisabled,
  onError,
  variant = 'floating',
  labelText = '秘书语音播报',
  enabledCopy = '自动播放秘书语音',
}: Props) {
  const [settings, setSettings] = useState<TextToSpeechSettings | null>(externalSettings || null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (externalSettings) {
      setSettings(externalSettings);
      setLoading(false);
      return;
    }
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
  }, [externalSettings, loadSettings]);

  const enabled = settings?.enabled ?? false;
  const busy = loading || saving;
  const label = loading
    ? `正在读取${labelText}设置`
    : saving
      ? `正在保存${labelText}设置`
      : `${enabled ? '关闭' : '开启'}${labelText}`;

  async function ensureSettings() {
    let current = settings;
    if (current) {
      return current;
    }
    setLoading(true);
    try {
      current = await loadSettings();
      setSettings(current);
      return current;
    } catch {
      onError?.('语音播报设置暂时无法读取，请稍后再试。');
      return null;
    } finally {
      setLoading(false);
    }
  }

  async function saveNextSettings(next: TextToSpeechSettings, previous: TextToSpeechSettings) {
    setSettings(next);
    if (!next.enabled) {
      onDisabled?.();
    }
    setSaving(true);
    try {
      setSettings(await saveSettings(next));
    } catch {
      setSettings(previous);
      onError?.('语音播报设置暂时保存失败，请稍后再试。');
    } finally {
      setSaving(false);
    }
  }

  async function toggleSpeech() {
    if (busy) return;
    const current = await ensureSettings();
    if (!current) return;
    const next = officeSpeechSettingsWithEnabled(current, !current.enabled);
    await saveNextSettings(next, current);
  }

  async function setPlaybackMode(playbackMode: TextToSpeechPlaybackMode) {
    if (busy || settings?.playbackMode === playbackMode) return;
    const current = await ensureSettings();
    if (!current) return;
    await saveNextSettings({ ...current, playbackMode }, current);
  }

  async function setVoiceInputMode(voiceInputMode: TextToSpeechVoiceInputMode) {
    if (busy || settings?.voiceInputMode === voiceInputMode) return;
    const current = await ensureSettings();
    if (!current) return;
    await saveNextSettings(officeSpeechSettingsWithVoiceInputMode(current, voiceInputMode), current);
  }

  async function setVoiceSendMode(voiceSendMode: TextToSpeechVoiceSendMode) {
    if (busy || settings?.voiceSendMode === voiceSendMode) return;
    const current = await ensureSettings();
    if (!current) return;
    await saveNextSettings(officeSpeechSettingsWithVoiceSendMode(current, voiceSendMode), current);
  }

  return (
    <div className={[
      'office-speech-control',
      `is-${variant}`,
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
      {settings && (
        <section className="office-speech-popover" aria-label={labelText}>
          <label className="office-speech-popover-toggle">
            <input type="checkbox" checked={enabled} onChange={toggleSpeech} disabled={busy} />
            <span>{enabledCopy}</span>
          </label>
          <div className="office-speech-popover-group">
            <strong>播放方式</strong>
            <div className="office-speech-segmented">
              <button type="button" className={settings.playbackMode === 'queue' ? 'active' : ''} onClick={() => setPlaybackMode('queue')} disabled={busy}>
                排队
              </button>
              <button type="button" className={settings.playbackMode === 'interrupt' ? 'active' : ''} onClick={() => setPlaybackMode('interrupt')} disabled={busy}>
                打断
              </button>
            </div>
          </div>
          <div className="office-speech-popover-group">
            <strong>收音模式</strong>
            <div className="office-speech-segmented">
              <button type="button" className={settings.voiceInputMode === 'manual' ? 'active' : ''} onClick={() => setVoiceInputMode('manual')} disabled={busy}>
                {officeSpeechVoiceInputModeLabel('manual')}
              </button>
              <button type="button" className={settings.voiceInputMode === 'always_on' ? 'active' : ''} onClick={() => setVoiceInputMode('always_on')} disabled={busy}>
                {officeSpeechVoiceInputModeLabel('always_on')}
              </button>
            </div>
          </div>
          <div className="office-speech-popover-group">
            <strong>语音发送</strong>
            <div className="office-speech-segmented">
              <button type="button" className={settings.voiceSendMode === 'queue' ? 'active' : ''} onClick={() => setVoiceSendMode('queue')} disabled={busy}>
                {officeSpeechVoiceSendModeLabel('queue')}
              </button>
              <button type="button" className={settings.voiceSendMode === 'interrupt' ? 'active' : ''} onClick={() => setVoiceSendMode('interrupt')} disabled={busy}>
                {officeSpeechVoiceSendModeLabel('interrupt')}
              </button>
            </div>
          </div>
        </section>
      )}
    </div>
  );
}
