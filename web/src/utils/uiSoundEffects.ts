export type UiSoundEffect = 'enter-office' | 'open-entry' | 'switch-tab' | 'select';

type ToneStep = {
  frequency: number;
  at: number;
  duration: number;
  gain: number;
  type?: OscillatorType;
};

let audioContext: AudioContext | null = null;
let lastPlayedAt = 0;

function getAudioContext() {
  if (!audioContext) {
    audioContext = new AudioContext();
  }
  return audioContext;
}

function effectSteps(effect: UiSoundEffect): ToneStep[] {
  switch (effect) {
    case 'enter-office':
      return [
        { frequency: 392, at: 0, duration: 0.08, gain: 0.042, type: 'triangle' },
        { frequency: 587.33, at: 0.07, duration: 0.12, gain: 0.036, type: 'triangle' },
      ];
    case 'open-entry':
      return [
        { frequency: 523.25, at: 0, duration: 0.06, gain: 0.034, type: 'sine' },
        { frequency: 659.25, at: 0.045, duration: 0.08, gain: 0.026, type: 'triangle' },
      ];
    case 'switch-tab':
      return [
        { frequency: 880, at: 0, duration: 0.045, gain: 0.026, type: 'square' },
      ];
    case 'select':
    default:
      return [
        { frequency: 698.46, at: 0, duration: 0.052, gain: 0.022, type: 'sine' },
      ];
  }
}

export function playUiSound(effect: UiSoundEffect) {
  if (typeof window === 'undefined') return;
  const nowMs = window.performance.now();
  if (nowMs - lastPlayedAt < 45) return;
  lastPlayedAt = nowMs;

  const context = getAudioContext();
  const start = context.currentTime + 0.004;
  if (context.state === 'suspended') {
    context.resume().catch(() => undefined);
  }

  for (const step of effectSteps(effect)) {
    const oscillator = context.createOscillator();
    const gain = context.createGain();
    const filter = context.createBiquadFilter();
    const stepStart = start + step.at;
    const stepEnd = stepStart + step.duration;

    oscillator.type = step.type || 'sine';
    oscillator.frequency.setValueAtTime(step.frequency, stepStart);
    filter.type = 'lowpass';
    filter.frequency.setValueAtTime(2200, stepStart);
    gain.gain.setValueAtTime(0.0001, stepStart);
    gain.gain.exponentialRampToValueAtTime(step.gain, stepStart + 0.008);
    gain.gain.exponentialRampToValueAtTime(0.0001, stepEnd);

    oscillator.connect(filter);
    filter.connect(gain);
    gain.connect(context.destination);
    oscillator.start(stepStart);
    oscillator.stop(stepEnd + 0.02);
  }
}
