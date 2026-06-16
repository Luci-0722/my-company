import { useEffect, useRef, useState } from 'react';

export type BackgroundMusicScene =
  | 'onboarding'
  | 'company-office'
  | 'team-office'
  | 'team-overview'
  | 'team-chat'
  | 'code-review'
  | 'terminal'
  | 'files'
  | 'settings'
  | 'employees';

type TrackDefinition = {
  key: BackgroundMusicScene;
  title: string;
  description: string;
  tempo: number;
  rootMidi: number;
  scale: number[];
  loopBars: number;
  volume: number;
  progression: number[][];
  melody: number[];
  bass: number[];
  accentEvery: number;
  sparkle: boolean;
};

const MUSIC_ENABLED_KEY = 'nocode-background-music-enabled';
const MUSIC_VOLUME_KEY = 'nocode-background-music-volume';
const DEFAULT_VOLUME = 0.26;
const SCHEDULE_AHEAD_SECONDS = 0.85;
const SCHEDULER_INTERVAL_MS = 160;

const TRACKS: Record<BackgroundMusicScene, TrackDefinition> = {
  onboarding: {
    key: 'onboarding',
    title: '初次开张',
    description: '温暖慢速钢琴，适合创建公司和配置模型。',
    tempo: 68,
    rootMidi: 57,
    scale: [0, 2, 4, 7, 9],
    loopBars: 48,
    volume: 0.82,
    progression: [[0, 2, 4], [3, 5, 0], [4, 1, 3], [0, 2, 4]],
    melody: [4, 2, 0, 2, 4, 5, 4, 2, 0, 2, 4, 7, 5, 4, 2, 0],
    bass: [0, 3, 4, 0],
    accentEvery: 8,
    sparkle: false,
  },
  'company-office': {
    key: 'company-office',
    title: '董事长办公室',
    description: '沉稳钢琴与低音铺底，给公司中枢一点仪式感。',
    tempo: 74,
    rootMidi: 50,
    scale: [0, 2, 3, 7, 9],
    loopBars: 64,
    volume: 0.72,
    progression: [[0, 2, 4], [5, 1, 3], [3, 5, 0], [4, 1, 3]],
    melody: [7, 5, 4, 2, 3, 5, 3, 1, 0, 2, 3, 5, 4, 2, 0, 2],
    bass: [0, 5, 3, 4],
    accentEvery: 16,
    sparkle: true,
  },
  'team-office': {
    key: 'team-office',
    title: '项目办公室',
    description: '轻快循环钢琴，贴合像素办公室里的忙碌节奏。',
    tempo: 92,
    rootMidi: 55,
    scale: [0, 2, 4, 7, 9],
    loopBars: 64,
    volume: 0.66,
    progression: [[0, 2, 4], [4, 6, 1], [5, 0, 2], [3, 5, 0]],
    melody: [0, 2, 4, 7, 6, 4, 2, 4, 5, 7, 9, 7, 4, 2, 0, 2],
    bass: [0, 4, 5, 3],
    accentEvery: 8,
    sparkle: true,
  },
  'team-overview': {
    key: 'team-overview',
    title: '工作台概览',
    description: '清爽中速电钢，适合扫视状态和任务面板。',
    tempo: 86,
    rootMidi: 53,
    scale: [0, 2, 4, 7, 11],
    loopBars: 64,
    volume: 0.58,
    progression: [[0, 2, 4], [5, 0, 2], [3, 5, 0], [4, 6, 1]],
    melody: [2, 4, 7, 4, 2, 0, 2, 4, 7, 9, 7, 4, 2, 4, 2, 0],
    bass: [0, 5, 3, 4],
    accentEvery: 12,
    sparkle: false,
  },
  'team-chat': {
    key: 'team-chat',
    title: '专注聊天',
    description: '留白更多的慢速钢琴，降低阅读和输入时的干扰。',
    tempo: 70,
    rootMidi: 52,
    scale: [0, 2, 3, 7, 10],
    loopBars: 56,
    volume: 0.5,
    progression: [[0, 2, 4], [3, 5, 0], [5, 0, 2], [4, 1, 3]],
    melody: [4, 3, 2, 0, 2, 3, 5, 3, 2, 0, 2, 4, 3, 2, 0, 2],
    bass: [0, 3, 5, 4],
    accentEvery: 16,
    sparkle: false,
  },
  'code-review': {
    key: 'code-review',
    title: '审查节拍',
    description: '短句钢琴动机，保持审查变更时的判断感。',
    tempo: 82,
    rootMidi: 54,
    scale: [0, 1, 5, 7, 10],
    loopBars: 64,
    volume: 0.54,
    progression: [[0, 2, 4], [4, 1, 3], [3, 5, 0], [2, 4, 6]],
    melody: [7, 5, 2, 1, 0, 1, 2, 5, 4, 2, 1, 0, 2, 4, 5, 2],
    bass: [0, 4, 3, 2],
    accentEvery: 8,
    sparkle: false,
  },
  terminal: {
    key: 'terminal',
    title: '终端脉冲',
    description: '更低更克制的重复型钢琴，适合看命令输出。',
    tempo: 96,
    rootMidi: 45,
    scale: [0, 2, 5, 7, 10],
    loopBars: 64,
    volume: 0.48,
    progression: [[0, 2, 4], [0, 2, 5], [3, 5, 0], [4, 1, 3]],
    melody: [0, 2, 0, 5, 0, 2, 0, 7, 0, 2, 0, 5, 3, 2, 0, 2],
    bass: [0, 0, 3, 4],
    accentEvery: 4,
    sparkle: false,
  },
  files: {
    key: 'files',
    title: '文件浏览',
    description: '明亮分解和弦，适合在项目文件间移动。',
    tempo: 88,
    rootMidi: 60,
    scale: [0, 2, 4, 7, 9],
    loopBars: 64,
    volume: 0.5,
    progression: [[0, 2, 4], [3, 5, 0], [4, 6, 1], [5, 0, 2]],
    melody: [0, 4, 7, 9, 7, 4, 2, 4, 5, 9, 7, 5, 4, 2, 0, 2],
    bass: [0, 3, 4, 5],
    accentEvery: 8,
    sparkle: true,
  },
  settings: {
    key: 'settings',
    title: '设置室',
    description: '稳定、低起伏的钢琴垫底，避免配置时分心。',
    tempo: 64,
    rootMidi: 48,
    scale: [0, 2, 4, 7, 9],
    loopBars: 48,
    volume: 0.46,
    progression: [[0, 2, 4], [5, 0, 2], [4, 6, 1], [3, 5, 0]],
    melody: [2, 4, 2, 0, 2, 5, 4, 2, 0, 2, 4, 2, 5, 4, 2, 0],
    bass: [0, 5, 4, 3],
    accentEvery: 16,
    sparkle: false,
  },
  employees: {
    key: 'employees',
    title: '员工档案',
    description: '亲和的钢琴小品，适合查看员工资料和公司通讯。',
    tempo: 78,
    rootMidi: 55,
    scale: [0, 2, 4, 7, 9],
    loopBars: 56,
    volume: 0.52,
    progression: [[0, 2, 4], [4, 6, 1], [3, 5, 0], [5, 0, 2]],
    melody: [4, 7, 9, 7, 4, 2, 4, 5, 7, 5, 4, 2, 0, 2, 4, 2],
    bass: [0, 4, 3, 5],
    accentEvery: 8,
    sparkle: true,
  },
};

function readInitialEnabled() {
  return localStorage.getItem(MUSIC_ENABLED_KEY) === 'true';
}

function readInitialVolume() {
  const value = Number(localStorage.getItem(MUSIC_VOLUME_KEY));
  return Number.isFinite(value) ? Math.min(Math.max(value, 0.08), 0.7) : DEFAULT_VOLUME;
}

function midiToFrequency(midi: number) {
  return 440 * 2 ** ((midi - 69) / 12);
}

function scaleNote(track: TrackDefinition, degree: number, octaveOffset = 0) {
  const scaleLength = track.scale.length;
  const octave = Math.floor(degree / scaleLength) + octaveOffset;
  const normalized = ((degree % scaleLength) + scaleLength) % scaleLength;
  return track.rootMidi + track.scale[normalized] + octave * 12;
}

class ProceduralMusicPlayer {
  private context: AudioContext | null = null;
  private masterGain: GainNode | null = null;
  private timer: number | null = null;
  private track: TrackDefinition;
  private nextNoteTime = 0;
  private step = 0;
  private volume: number;

  constructor(track: TrackDefinition, volume: number) {
    this.track = track;
    this.volume = volume;
  }

  async start() {
    if (!this.context) {
      this.context = new AudioContext();
      this.masterGain = this.context.createGain();
      this.masterGain.gain.value = 0;
      this.masterGain.connect(this.context.destination);
    }
    if (this.timer !== null) {
      window.clearInterval(this.timer);
      this.timer = null;
    }
    if (this.context.state === 'suspended') {
      await this.context.resume();
    }
    this.nextNoteTime = this.context.currentTime + 0.04;
    this.fadeTo(this.track.volume * this.volume);
    this.timer = window.setInterval(() => this.schedule(), SCHEDULER_INTERVAL_MS);
    this.schedule();
  }

  stop() {
    if (this.timer !== null) {
      window.clearInterval(this.timer);
      this.timer = null;
    }
    this.fadeTo(0);
  }

  setTrack(track: TrackDefinition) {
    if (this.track.key === track.key) return;
    this.track = track;
    this.step = 0;
  }

  setVolume(volume: number) {
    this.volume = volume;
    this.fadeTo(this.track.volume * this.volume);
  }

  dispose() {
    this.stop();
    this.context?.close().catch(() => undefined);
    this.context = null;
    this.masterGain = null;
  }

  private fadeTo(value: number) {
    if (!this.context || !this.masterGain) return;
    const gain = this.masterGain.gain;
    gain.cancelScheduledValues(this.context.currentTime);
    gain.setTargetAtTime(value, this.context.currentTime, 0.35);
  }

  private schedule() {
    if (!this.context || !this.masterGain) return;
    const secondsPerBeat = 60 / this.track.tempo;
    const stepDuration = secondsPerBeat / 2;
    while (this.nextNoteTime < this.context.currentTime + SCHEDULE_AHEAD_SECONDS) {
      this.scheduleStep(this.step, this.nextNoteTime, stepDuration);
      this.nextNoteTime += stepDuration;
      this.step = (this.step + 1) % (this.track.loopBars * 8);
    }
  }

  private scheduleStep(step: number, time: number, stepDuration: number) {
    const bar = Math.floor(step / 8);
    const inBar = step % 8;
    const phraseStep = step % this.track.melody.length;
    const chord = this.track.progression[bar % this.track.progression.length];
    const bassDegree = this.track.bass[bar % this.track.bass.length];

    if (inBar === 0) {
      this.playNote(scaleNote(this.track, bassDegree, -2), time, stepDuration * 7.4, 0.24, 'bass');
      chord.forEach((degree, index) => {
        this.playNote(scaleNote(this.track, degree, -1), time + index * 0.025, stepDuration * 5.5, 0.13, 'chord');
      });
    }

    if (inBar === 4) {
      chord.forEach((degree, index) => {
        this.playNote(scaleNote(this.track, degree, 0), time + index * 0.018, stepDuration * 3.4, 0.08, 'chord');
      });
    }

    if (inBar % 2 === 0) {
      const phrase = Math.floor(bar / Math.max(1, this.track.accentEvery));
      const melodyDegree = this.track.melody[(phraseStep + phrase) % this.track.melody.length];
      const octave = bar % (this.track.accentEvery * 2) >= this.track.accentEvery ? 1 : 0;
      this.playNote(scaleNote(this.track, melodyDegree, octave), time + 0.03, stepDuration * 1.7, 0.11, 'melody');
    }

    if (this.track.sparkle && inBar === 6 && bar % 4 !== 3) {
      const top = this.track.melody[(phraseStep + 5) % this.track.melody.length];
      this.playNote(scaleNote(this.track, top, 2), time + 0.02, stepDuration * 1.8, 0.055, 'sparkle');
    }
  }

  private playNote(midi: number, time: number, duration: number, gainValue: number, voice: 'bass' | 'chord' | 'melody' | 'sparkle') {
    if (!this.context || !this.masterGain) return;
    const frequency = midiToFrequency(midi);
    const output = this.context.createGain();
    const filter = this.context.createBiquadFilter();
    const oscillator = this.context.createOscillator();
    const overtone = this.context.createOscillator();

    filter.type = 'lowpass';
    filter.frequency.setValueAtTime(voice === 'sparkle' ? 5200 : voice === 'bass' ? 1100 : 2800, time);
    filter.Q.setValueAtTime(0.8, time);

    output.gain.setValueAtTime(0.0001, time);
    output.gain.exponentialRampToValueAtTime(gainValue, time + 0.018);
    output.gain.exponentialRampToValueAtTime(Math.max(gainValue * 0.38, 0.0001), time + duration * 0.48);
    output.gain.exponentialRampToValueAtTime(0.0001, time + duration);

    oscillator.type = voice === 'bass' ? 'sine' : 'triangle';
    oscillator.frequency.setValueAtTime(frequency, time);
    oscillator.detune.setValueAtTime(voice === 'sparkle' ? 4 : -3, time);

    overtone.type = 'sine';
    overtone.frequency.setValueAtTime(frequency * 2, time);
    overtone.detune.setValueAtTime(voice === 'melody' ? 6 : 0, time);

    oscillator.connect(filter);
    overtone.connect(filter);
    filter.connect(output);
    output.connect(this.masterGain);

    oscillator.start(time);
    overtone.start(time);
    oscillator.stop(time + duration + 0.04);
    overtone.stop(time + duration + 0.04);
  }
}

export function BackgroundMusic({ scene }: { scene: BackgroundMusicScene }) {
  const [enabled, setEnabled] = useState(readInitialEnabled);
  const [volume, setVolume] = useState(readInitialVolume);
  const playerRef = useRef<ProceduralMusicPlayer | null>(null);
  const track = TRACKS[scene] || TRACKS['team-overview'];

  useEffect(() => {
    localStorage.setItem(MUSIC_ENABLED_KEY, String(enabled));
    if (!enabled) {
      playerRef.current?.stop();
      return;
    }
    if (!playerRef.current) {
      playerRef.current = new ProceduralMusicPlayer(track, volume);
    }
    playerRef.current.setTrack(track);
    playerRef.current.setVolume(volume);
    playerRef.current.start().catch(() => {
      setEnabled(false);
    });
  }, [enabled, track, volume]);

  useEffect(() => () => {
    playerRef.current?.dispose();
    playerRef.current = null;
  }, []);

  function updateVolume(value: number) {
    const next = Math.min(Math.max(value, 0.08), 0.7);
    setVolume(next);
    localStorage.setItem(MUSIC_VOLUME_KEY, String(next));
  }

  return (
    <div className={enabled ? 'background-music-control is-playing' : 'background-music-control'}>
      <button
        type="button"
        className="background-music-toggle"
        aria-pressed={enabled}
        aria-label={enabled ? '关闭背景音乐' : '开启背景音乐'}
        title={enabled ? `正在播放：${track.title}` : '开启背景音乐'}
        onClick={() => setEnabled((current) => !current)}
      >
        <span aria-hidden="true">{enabled ? '♪' : '♫'}</span>
      </button>
      <div className="background-music-panel" aria-live="polite">
        <strong>{track.title}</strong>
        <span>{track.description}</span>
        <label>
          音量
          <input
            type="range"
            min="0.08"
            max="0.7"
            step="0.01"
            value={volume}
            onChange={(event) => updateVolume(Number(event.target.value))}
          />
        </label>
      </div>
    </div>
  );
}
