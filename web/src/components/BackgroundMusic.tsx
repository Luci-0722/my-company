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

type AudioTrackKey =
  | 'kevin-gymnopedie-1'
  | 'kevin-gymnopedie-2'
  | 'kevin-gymnopedie-3'
  | 'kevin-carefree'
  | 'kevin-easy-lemon';

type SyntheticTrackKey =
  | 'summer-corridor'
  | 'chairman-waltz'
  | 'pixel-rag'
  | 'quiet-chat'
  | 'review-nocturne'
  | 'terminal-ostinato'
  | 'file-rain'
  | 'settings-lullaby'
  | 'employee-album';

type TrackKey = AudioTrackKey | SyntheticTrackKey;

type TrackBase = {
  key: TrackKey;
  title: string;
  description: string;
  volume: number;
};

type AudioTrackDefinition = TrackBase & {
  key: AudioTrackKey;
  kind: 'audio';
  artist: string;
  license: string;
  attribution: string;
  sourceUrl: string;
  audioUrl: string;
};

type SyntheticTrackDefinition = TrackBase & {
  key: SyntheticTrackKey;
  kind: 'synth';
  tempo: number;
  rootMidi: number;
  scale: number[];
  meter: 3 | 4;
  loopBars: number;
  style: 'ost' | 'waltz' | 'rag' | 'nocturne' | 'minimal';
  progression: number[][];
  melody: Array<number | null>;
  bass: number[];
  color: number[];
};

type TrackDefinition = AudioTrackDefinition | SyntheticTrackDefinition;

const MUSIC_ENABLED_KEY = 'nocode-background-music-enabled';
const MUSIC_VOLUME_KEY = 'nocode-background-music-volume';
const MUSIC_TRACK_KEY = 'nocode-background-music-track-key';
const MUSIC_AUTO_KEY = 'nocode-background-music-auto-scene';
const DEFAULT_VOLUME = 0.24;
const SCHEDULE_AHEAD_SECONDS = 0.95;
const SCHEDULER_INTERVAL_MS = 140;

const AUDIO_TRACKS: AudioTrackDefinition[] = [
  {
    key: 'kevin-gymnopedie-1',
    kind: 'audio',
    title: 'Gymnopedie No. 1',
    description: 'Satie 钢琴小品，节奏很慢，适合阅读、设置和夜间办公。',
    volume: 0.74,
    artist: 'Kevin MacLeod',
    license: 'CC BY 3.0',
    attribution: '"Gymnopedie No. 1" Kevin MacLeod (incompetech.com) Licensed under Creative Commons: By Attribution 3.0 License',
    sourceUrl: 'https://commons.wikimedia.org/wiki/File:Gymnopedie_No._1_(ISRC_USUAN1100787).mp3',
    audioUrl: 'https://upload.wikimedia.org/wikipedia/commons/2/2a/Gymnopedie_No._1_%28ISRC_USUAN1100787%29.mp3',
  },
  {
    key: 'kevin-gymnopedie-2',
    kind: 'audio',
    title: 'Gymnopedie No. 2',
    description: '更安静的古典钢琴循环，适合董事长办公室、终端等待和长时间停留。',
    volume: 0.72,
    artist: 'Kevin MacLeod',
    license: 'CC BY 3.0',
    attribution: '"Gymnopedie No. 2" Kevin MacLeod (incompetech.com) Licensed under Creative Commons: By Attribution 3.0 License',
    sourceUrl: 'https://commons.wikimedia.org/wiki/File:Gymnopedie_No._2_(ISRC_USUAN1100786).mp3',
    audioUrl: 'https://upload.wikimedia.org/wikipedia/commons/2/20/Gymnopedie_No._2_%28ISRC_USUAN1100786%29.mp3',
  },
  {
    key: 'kevin-gymnopedie-3',
    kind: 'audio',
    title: 'Gymnopedie No. 3',
    description: '朴素的钢琴旋律，适合审查 diff、整理文件和低干扰工作。',
    volume: 0.72,
    artist: 'Kevin MacLeod',
    license: 'CC BY 3.0',
    attribution: '"Gymnopedie No. 3" Kevin MacLeod (incompetech.com) Licensed under Creative Commons: By Attribution 3.0 License',
    sourceUrl: 'https://commons.wikimedia.org/wiki/File:Gymnopedie_No._3_(ISRC_USUAN1100785).mp3',
    audioUrl: 'https://upload.wikimedia.org/wikipedia/commons/1/18/Gymnopedie_No._3_%28ISRC_USUAN1100785%29.mp3',
  },
  {
    key: 'kevin-carefree',
    kind: 'audio',
    title: 'Carefree',
    description: '明亮但不尖锐的轻快纯音乐，适合团队概览和员工管理。',
    volume: 0.58,
    artist: 'Kevin MacLeod',
    license: 'CC BY 3.0',
    attribution: '"Carefree" Kevin MacLeod (incompetech.com) Licensed under Creative Commons: By Attribution 3.0 License',
    sourceUrl: 'https://commons.wikimedia.org/wiki/File:Carefree_(ISRC_USUAN1400037).mp3',
    audioUrl: 'https://upload.wikimedia.org/wikipedia/commons/f/f5/Carefree_%28ISRC_USUAN1400037%29.mp3',
  },
  {
    key: 'kevin-easy-lemon',
    kind: 'audio',
    title: 'Easy Lemon',
    description: '轻松、干净的办公室背景音乐，适合项目办公室和浏览文件。',
    volume: 0.6,
    artist: 'Kevin MacLeod',
    license: 'CC BY 3.0',
    attribution: '"Easy Lemon" Kevin MacLeod (incompetech.com) Licensed under Creative Commons: By Attribution 3.0 License',
    sourceUrl: 'https://commons.wikimedia.org/wiki/File:Easy_Lemon_(ISRC_USUAN1200076).mp3',
    audioUrl: 'https://upload.wikimedia.org/wikipedia/commons/0/0c/Easy_Lemon_%28ISRC_USUAN1200076%29.mp3',
  },
];

const SYNTH_TRACKS: SyntheticTrackDefinition[] = [
  {
    key: 'summer-corridor',
    kind: 'synth',
    title: '夏日走廊',
    description: '清亮右手主题加分解和弦，参考夏日电影钢琴曲的明快感，但旋律为原创。',
    tempo: 84,
    rootMidi: 60,
    scale: [0, 2, 4, 7, 9, 11],
    meter: 4,
    loopBars: 64,
    volume: 0.7,
    style: 'ost',
    progression: [[0, 2, 4], [4, 6, 1], [5, 0, 2], [3, 5, 0], [0, 2, 4], [2, 4, 6], [5, 0, 2], [4, 6, 1]],
    melody: [4, 5, 7, null, 9, 7, 5, 4, 2, 4, 5, null, 7, 5, 4, 2, 0, 2, 4, null, 5, 7, 9, 7, 5, 4, 2, null, 4, 2, 0, null],
    bass: [0, 4, 5, 3, 0, 2, 5, 4],
    color: [6, 9],
  },
  {
    key: 'chairman-waltz',
    kind: 'synth',
    title: '夜色圆舞曲',
    description: '三拍子钢琴圆舞曲，适合董事长办公室和夜间场景。',
    tempo: 132,
    rootMidi: 53,
    scale: [0, 2, 3, 7, 9, 10],
    meter: 3,
    loopBars: 96,
    volume: 0.58,
    style: 'waltz',
    progression: [[0, 2, 4], [5, 1, 3], [3, 5, 0], [4, 1, 3], [0, 2, 4], [2, 4, 6], [5, 0, 2], [4, 1, 3]],
    melody: [7, null, 5, 4, null, 2, 3, null, 5, 7, null, 8, 7, null, 5, 3, null, 2, 0, null, 2, 3, null, 5],
    bass: [0, 5, 3, 4, 0, 2, 5, 4],
    color: [5, 8],
  },
  {
    key: 'pixel-rag',
    kind: 'synth',
    title: '像素拉格',
    description: '借鉴公版 ragtime 的切分和 stride bass，让办公室更有活力。',
    tempo: 98,
    rootMidi: 55,
    scale: [0, 2, 4, 5, 7, 9, 10],
    meter: 4,
    loopBars: 64,
    volume: 0.54,
    style: 'rag',
    progression: [[0, 2, 4], [3, 5, 0], [4, 6, 1], [0, 2, 5], [5, 0, 2], [2, 4, 6], [3, 5, 0], [4, 6, 1]],
    melody: [7, null, 5, 6, 7, null, 9, 7, 5, null, 4, 5, 6, null, 7, 5, 4, null, 2, 4, 5, null, 6, 7, 9, null, 7, 6, 5, null, 4, 2],
    bass: [0, 3, 4, 0, 5, 2, 3, 4],
    color: [6, 10],
  },
  {
    key: 'quiet-chat',
    kind: 'synth',
    title: '低声聊天',
    description: '少音符、长尾音，适合读消息和打字，不抢注意力。',
    tempo: 68,
    rootMidi: 52,
    scale: [0, 2, 3, 7, 10],
    meter: 4,
    loopBars: 56,
    volume: 0.44,
    style: 'minimal',
    progression: [[0, 2, 4], [3, 5, 0], [5, 0, 2], [4, 1, 3]],
    melody: [4, null, null, 3, 2, null, 0, null, 2, null, 3, null, 5, null, 3, null, 2, null, null, 0, 2, null, 4, null],
    bass: [0, 3, 5, 4],
    color: [5],
  },
  {
    key: 'review-nocturne',
    kind: 'synth',
    title: '审查夜曲',
    description: '夜曲式左手琶音，右手短动机，适合看 diff。',
    tempo: 76,
    rootMidi: 54,
    scale: [0, 1, 5, 7, 10],
    meter: 4,
    loopBars: 64,
    volume: 0.48,
    style: 'nocturne',
    progression: [[0, 2, 4], [4, 1, 3], [3, 5, 0], [2, 4, 6], [0, 2, 4], [5, 0, 2], [4, 1, 3], [3, 5, 0]],
    melody: [7, null, 5, null, 2, 1, 0, null, 1, null, 2, null, 5, 4, 2, null, 4, null, 5, null, 7, 5, 4, null],
    bass: [0, 4, 3, 2, 0, 5, 4, 3],
    color: [6, 8],
  },
  {
    key: 'terminal-ostinato',
    kind: 'synth',
    title: '终端固定音型',
    description: '低音重复动机和简短高音回答，等待命令输出时更稳定。',
    tempo: 92,
    rootMidi: 45,
    scale: [0, 2, 5, 7, 10],
    meter: 4,
    loopBars: 64,
    volume: 0.42,
    style: 'minimal',
    progression: [[0, 2, 4], [0, 2, 5], [3, 5, 0], [4, 1, 3]],
    melody: [0, null, 2, null, 0, null, 5, null, 0, null, 2, null, 3, 2, 0, null],
    bass: [0, 0, 3, 4],
    color: [5],
  },
  {
    key: 'file-rain',
    kind: 'synth',
    title: '雨后文件夹',
    description: '雨滴感高音和明亮分解和弦，适合浏览文件。',
    tempo: 88,
    rootMidi: 59,
    scale: [0, 2, 4, 7, 9, 11],
    meter: 4,
    loopBars: 64,
    volume: 0.48,
    style: 'ost',
    progression: [[0, 2, 4], [3, 5, 0], [4, 6, 1], [5, 0, 2], [0, 2, 4], [5, 0, 2], [3, 5, 0], [4, 6, 1]],
    melody: [0, 4, 7, null, 9, 7, 4, 2, 5, 9, 7, null, 5, 4, 2, 0, 2, 4, 5, null, 7, 9, 7, 5],
    bass: [0, 3, 4, 5, 0, 5, 3, 4],
    color: [6, 10],
  },
  {
    key: 'settings-lullaby',
    kind: 'synth',
    title: '设置摇篮曲',
    description: '稳定低起伏钢琴，避免配置时烦躁。',
    tempo: 62,
    rootMidi: 48,
    scale: [0, 2, 4, 7, 9],
    meter: 4,
    loopBars: 48,
    volume: 0.42,
    style: 'nocturne',
    progression: [[0, 2, 4], [5, 0, 2], [4, 6, 1], [3, 5, 0]],
    melody: [2, null, 4, null, 2, null, 0, null, 2, null, 5, 4, 2, null, 0, null],
    bass: [0, 5, 4, 3],
    color: [5],
  },
  {
    key: 'employee-album',
    kind: 'synth',
    title: '员工相册',
    description: '亲和的钢琴小品，像翻看档案照片。',
    tempo: 78,
    rootMidi: 55,
    scale: [0, 2, 4, 7, 9],
    meter: 4,
    loopBars: 56,
    volume: 0.5,
    style: 'ost',
    progression: [[0, 2, 4], [4, 6, 1], [3, 5, 0], [5, 0, 2]],
    melody: [4, 7, 9, null, 7, 4, 2, 4, 5, 7, 5, null, 4, 2, 0, 2, 4, null, 5, 7, 9, 7, 5, 4],
    bass: [0, 4, 3, 5],
    color: [6, 9],
  },
];

const TRACKS: TrackDefinition[] = [...AUDIO_TRACKS, ...SYNTH_TRACKS];
const TRACK_BY_KEY = Object.fromEntries(TRACKS.map((track) => [track.key, track])) as Record<TrackKey, TrackDefinition>;

const SCENE_TRACKS: Record<BackgroundMusicScene, TrackKey> = {
  onboarding: 'kevin-gymnopedie-1',
  'company-office': 'kevin-gymnopedie-2',
  'team-office': 'kevin-easy-lemon',
  'team-overview': 'kevin-carefree',
  'team-chat': 'kevin-gymnopedie-1',
  'code-review': 'kevin-gymnopedie-3',
  terminal: 'kevin-gymnopedie-2',
  files: 'kevin-easy-lemon',
  settings: 'kevin-gymnopedie-1',
  employees: 'kevin-carefree',
};

function readInitialEnabled() {
  return localStorage.getItem(MUSIC_ENABLED_KEY) === 'true';
}

function readInitialVolume() {
  const value = Number(localStorage.getItem(MUSIC_VOLUME_KEY));
  return Number.isFinite(value) ? Math.min(Math.max(value, 0.08), 0.7) : DEFAULT_VOLUME;
}

function readInitialAutoScene() {
  return localStorage.getItem(MUSIC_AUTO_KEY) !== 'false';
}

function readInitialTrackKey(scene: BackgroundMusicScene): TrackKey {
  const stored = localStorage.getItem(MUSIC_TRACK_KEY);
  return stored && stored in TRACK_BY_KEY ? stored as TrackKey : SCENE_TRACKS[scene];
}

function midiToFrequency(midi: number) {
  return 440 * 2 ** ((midi - 69) / 12);
}

function scaleNote(track: SyntheticTrackDefinition, degree: number, octaveOffset = 0) {
  const scaleLength = track.scale.length;
  const octave = Math.floor(degree / scaleLength) + octaveOffset;
  const normalized = ((degree % scaleLength) + scaleLength) % scaleLength;
  return track.rootMidi + track.scale[normalized] + octave * 12;
}

function rotate<T>(values: T[], offset: number) {
  return values.map((_, index) => values[(index + offset) % values.length]);
}

class ProceduralMusicPlayer {
  private context: AudioContext | null = null;
  private masterGain: GainNode | null = null;
  private delay: DelayNode | null = null;
  private delayGain: GainNode | null = null;
  private compressor: DynamicsCompressorNode | null = null;
  private timer: number | null = null;
  private track: SyntheticTrackDefinition;
  private nextNoteTime = 0;
  private step = 0;
  private volume: number;

  constructor(track: SyntheticTrackDefinition, volume: number) {
    this.track = track;
    this.volume = volume;
  }

  async start() {
    if (!this.context) {
      this.context = new AudioContext();
      this.masterGain = this.context.createGain();
      this.delay = this.context.createDelay(1.8);
      this.delayGain = this.context.createGain();
      this.compressor = this.context.createDynamicsCompressor();

      this.masterGain.gain.value = 0;
      this.delay.delayTime.value = 0.24;
      this.delayGain.gain.value = 0.12;
      this.compressor.threshold.value = -26;
      this.compressor.ratio.value = 2.5;
      this.compressor.attack.value = 0.012;
      this.compressor.release.value = 0.28;

      this.masterGain.connect(this.compressor);
      this.masterGain.connect(this.delay);
      this.delay.connect(this.delayGain);
      this.delayGain.connect(this.compressor);
      this.compressor.connect(this.context.destination);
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

  setTrack(track: SyntheticTrackDefinition) {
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
    this.delay = null;
    this.delayGain = null;
    this.compressor = null;
  }

  private fadeTo(value: number) {
    if (!this.context || !this.masterGain) return;
    const gain = this.masterGain.gain;
    gain.cancelScheduledValues(this.context.currentTime);
    gain.setTargetAtTime(value, this.context.currentTime, 0.42);
  }

  private schedule() {
    if (!this.context || !this.masterGain) return;
    const secondsPerBeat = 60 / this.track.tempo;
    const stepDuration = secondsPerBeat / 2;
    const stepsPerBar = this.track.meter * 2;
    while (this.nextNoteTime < this.context.currentTime + SCHEDULE_AHEAD_SECONDS) {
      this.scheduleStep(this.step, this.nextNoteTime, stepDuration, stepsPerBar);
      this.nextNoteTime += stepDuration;
      this.step = (this.step + 1) % (this.track.loopBars * stepsPerBar);
    }
  }

  private scheduleStep(step: number, time: number, stepDuration: number, stepsPerBar: number) {
    const bar = Math.floor(step / stepsPerBar);
    const inBar = step % stepsPerBar;
    const chord = this.track.progression[bar % this.track.progression.length];
    const bassDegree = this.track.bass[bar % this.track.bass.length];
    const phraseOffset = Math.floor(bar / this.track.progression.length) % this.track.melody.length;
    const melodyDegree = this.track.melody[(step + phraseOffset) % this.track.melody.length];

    this.scheduleAccompaniment(chord, bassDegree, bar, inBar, time, stepDuration, stepsPerBar);

    if (melodyDegree !== null && this.shouldPlayMelody(inBar, bar)) {
      const octave = this.track.key === 'terminal-ostinato' ? 0 : bar % 16 >= 8 ? 1 : 0;
      const duration = this.track.style === 'minimal' ? stepDuration * 2.8 : stepDuration * 1.9;
      this.playNote(scaleNote(this.track, melodyDegree, octave + 1), time + 0.018, duration, 0.11, 'melody');
      if ((this.track.style === 'ost' || this.track.style === 'waltz') && bar % 4 === 2) {
        this.playNote(scaleNote(this.track, melodyDegree - 2, octave + 1), time + 0.024, duration * 0.8, 0.035, 'harmony');
      }
    }

    if ((this.track.style === 'ost' || this.track.style === 'nocturne') && inBar === stepsPerBar - 1 && bar % 4 !== 3) {
      const colorDegree = this.track.color[bar % this.track.color.length];
      this.playNote(scaleNote(this.track, colorDegree, 2), time + 0.02, stepDuration * 1.3, 0.04, 'sparkle');
    }
  }

  private shouldPlayMelody(inBar: number, bar: number) {
    if (this.track.style === 'rag') return inBar % 2 === 1 || inBar === 4;
    if (this.track.style === 'minimal') return inBar === 0 || inBar === 3 || (bar % 2 === 1 && inBar === 5);
    if (this.track.style === 'waltz') return inBar === 0 || inBar === 2 || inBar === 5;
    return inBar % 2 === 0;
  }

  private scheduleAccompaniment(chord: number[], bassDegree: number, bar: number, inBar: number, time: number, stepDuration: number, stepsPerBar: number) {
    const rotated = rotate(chord, bar % chord.length);
    if (this.track.style === 'waltz') {
      if (inBar === 0) {
        this.playNote(scaleNote(this.track, bassDegree, -2), time, stepDuration * 2.3, 0.2, 'bass');
      }
      if (inBar === 2 || inBar === 4) {
        rotated.forEach((degree, index) => {
          this.playNote(scaleNote(this.track, degree, -1), time + index * 0.018, stepDuration * 1.6, 0.085, 'chord');
        });
      }
      return;
    }

    if (this.track.style === 'rag') {
      if (inBar === 0 || inBar === 4) {
        this.playNote(scaleNote(this.track, bassDegree, -2), time, stepDuration * 1.45, 0.21, 'bass');
      }
      if (inBar === 2 || inBar === 6) {
        rotated.concat(this.track.color[bar % this.track.color.length]).forEach((degree, index) => {
          this.playNote(scaleNote(this.track, degree, -1), time + index * 0.014, stepDuration * 1.4, 0.075, 'chord');
        });
      }
      return;
    }

    if (this.track.style === 'nocturne') {
      const pattern = [bassDegree, chord[1], chord[2], chord[0], chord[1], chord[2], this.track.color[bar % this.track.color.length], chord[1]];
      const degree = pattern[inBar % pattern.length];
      const octave = inBar === 0 ? -2 : inBar < 4 ? -1 : 0;
      this.playNote(scaleNote(this.track, degree, octave), time, stepDuration * 1.75, inBar === 0 ? 0.19 : 0.07, inBar === 0 ? 'bass' : 'chord');
      return;
    }

    if (this.track.style === 'minimal') {
      if (inBar === 0 || inBar === stepsPerBar / 2) {
        this.playNote(scaleNote(this.track, bassDegree, -2), time, stepDuration * 3.8, 0.19, 'bass');
      }
      if (inBar === 1 || inBar === 5) {
        rotated.forEach((degree, index) => {
          this.playNote(scaleNote(this.track, degree, -1), time + index * 0.02, stepDuration * 2.4, 0.055, 'chord');
        });
      }
      return;
    }

    if (inBar === 0) {
      this.playNote(scaleNote(this.track, bassDegree, -2), time, stepDuration * 4.8, 0.2, 'bass');
    }
    const degree = [...rotated, this.track.color[bar % this.track.color.length]][inBar % 4];
    this.playNote(scaleNote(this.track, degree, inBar < 4 ? -1 : 0), time, stepDuration * 1.6, inBar === 0 ? 0.11 : 0.065, 'chord');
  }

  private playNote(midi: number, time: number, duration: number, gainValue: number, voice: 'bass' | 'chord' | 'melody' | 'harmony' | 'sparkle') {
    if (!this.context || !this.masterGain) return;
    const frequency = midiToFrequency(midi);
    const output = this.context.createGain();
    const filter = this.context.createBiquadFilter();
    const body = this.context.createOscillator();
    const hammer = this.context.createOscillator();

    filter.type = 'lowpass';
    filter.frequency.setValueAtTime(voice === 'sparkle' ? 6200 : voice === 'bass' ? 1050 : 3600, time);
    filter.frequency.exponentialRampToValueAtTime(voice === 'bass' ? 560 : 1800, time + duration);
    filter.Q.setValueAtTime(voice === 'sparkle' ? 1.1 : 0.75, time);

    output.gain.setValueAtTime(0.0001, time);
    output.gain.exponentialRampToValueAtTime(gainValue, time + 0.012);
    output.gain.exponentialRampToValueAtTime(Math.max(gainValue * 0.52, 0.0001), time + duration * 0.22);
    output.gain.exponentialRampToValueAtTime(0.0001, time + duration);

    body.type = voice === 'bass' ? 'sine' : 'triangle';
    body.frequency.setValueAtTime(frequency, time);
    body.detune.setValueAtTime(voice === 'sparkle' ? 3 : -2, time);

    hammer.type = 'sine';
    hammer.frequency.setValueAtTime(frequency * (voice === 'bass' ? 2 : 3), time);
    hammer.detune.setValueAtTime(voice === 'melody' ? 5 : 0, time);

    body.connect(filter);
    hammer.connect(filter);
    filter.connect(output);
    output.connect(this.masterGain);

    body.start(time);
    hammer.start(time);
    body.stop(time + duration + 0.04);
    hammer.stop(time + duration + 0.04);
  }
}

function trackIndex(key: TrackKey) {
  return Math.max(0, TRACKS.findIndex((track) => track.key === key));
}

export function BackgroundMusic({ scene }: { scene: BackgroundMusicScene }) {
  const [enabled, setEnabled] = useState(readInitialEnabled);
  const [volume, setVolume] = useState(readInitialVolume);
  const [autoScene, setAutoScene] = useState(readInitialAutoScene);
  const [selectedTrackKey, setSelectedTrackKey] = useState<TrackKey>(() => readInitialTrackKey(scene));
  const [panelOpen, setPanelOpen] = useState(false);
  const playerRef = useRef<ProceduralMusicPlayer | null>(null);
  const audioRef = useRef<HTMLAudioElement | null>(null);
  const rootRef = useRef<HTMLDivElement | null>(null);
  const sceneTrackKey = SCENE_TRACKS[scene];
  const activeTrackKey = autoScene ? sceneTrackKey : selectedTrackKey;
  const track = TRACK_BY_KEY[activeTrackKey] || TRACK_BY_KEY['summer-corridor'];
  const sceneTrack = TRACK_BY_KEY[sceneTrackKey] || TRACK_BY_KEY['kevin-gymnopedie-1'];

  useEffect(() => {
    if (autoScene) {
      setSelectedTrackKey(sceneTrackKey);
    }
  }, [autoScene, sceneTrackKey]);

  useEffect(() => {
    localStorage.setItem(MUSIC_ENABLED_KEY, String(enabled));
    localStorage.setItem(MUSIC_AUTO_KEY, String(autoScene));
    localStorage.setItem(MUSIC_TRACK_KEY, activeTrackKey);
    if (!enabled) {
      playerRef.current?.stop();
      audioRef.current?.pause();
      return;
    }

    if (track.kind === 'audio') {
      playerRef.current?.stop();
      const audio = audioRef.current;
      if (!audio) return;
      if (audio.src !== track.audioUrl) {
        audio.src = track.audioUrl;
      }
      audio.volume = track.volume * volume;
      audio.play().catch(() => undefined);
      return;
    }

    audioRef.current?.pause();
    if (!playerRef.current) {
      playerRef.current = new ProceduralMusicPlayer(track, volume);
    }
    playerRef.current.setTrack(track);
    playerRef.current.setVolume(volume);
    playerRef.current.start().catch(() => {
      setEnabled(false);
    });
  }, [activeTrackKey, autoScene, enabled, track, volume]);

  useEffect(() => () => {
    audioRef.current?.pause();
    audioRef.current = null;
    playerRef.current?.dispose();
    playerRef.current = null;
  }, []);

  useEffect(() => {
    if (!panelOpen) return undefined;
    function closeOnOutsidePointer(event: PointerEvent) {
      const target = event.target;
      if (target instanceof Node && rootRef.current?.contains(target)) {
        return;
      }
      setPanelOpen(false);
    }
    document.addEventListener('pointerdown', closeOnOutsidePointer);
    return () => document.removeEventListener('pointerdown', closeOnOutsidePointer);
  }, [panelOpen]);

  function updateVolume(value: number) {
    const next = Math.min(Math.max(value, 0.08), 0.7);
    setVolume(next);
    localStorage.setItem(MUSIC_VOLUME_KEY, String(next));
  }

  function playAudioTrack(audioTrack: AudioTrackDefinition) {
    const audio = audioRef.current;
    if (!audio) return Promise.resolve();
    playerRef.current?.stop();
    if (audio.src !== audioTrack.audioUrl) {
      audio.src = audioTrack.audioUrl;
    }
    audio.volume = audioTrack.volume * volume;
    return audio.play();
  }

  function selectTrack(key: TrackKey) {
    const nextTrack = TRACK_BY_KEY[key];
    setAutoScene(false);
    setSelectedTrackKey(key);
    if (enabled && nextTrack?.kind === 'audio') {
      playAudioTrack(nextTrack).catch(() => undefined);
    }
  }

  function selectRelativeTrack(offset: number) {
    const next = TRACKS[(trackIndex(activeTrackKey) + offset + TRACKS.length) % TRACKS.length];
    selectTrack(next.key);
  }

  function followScene() {
    setAutoScene(true);
    setSelectedTrackKey(sceneTrackKey);
    if (enabled && sceneTrack.kind === 'audio') {
      playAudioTrack(sceneTrack).catch(() => undefined);
    }
  }

  function toggleMusic() {
    const nextEnabled = !enabled;
    setEnabled(nextEnabled);
    setPanelOpen(true);
    if (nextEnabled && track.kind === 'audio') {
      playAudioTrack(track).catch(() => undefined);
    }
  }

  return (
    <div className={[
      'background-music-control',
      enabled ? 'is-playing' : '',
      panelOpen ? 'is-open' : '',
    ].filter(Boolean).join(' ')} ref={rootRef}>
      <button
        type="button"
        className="background-music-toggle"
        aria-pressed={enabled}
        aria-label={enabled ? '关闭背景音乐' : '开启背景音乐'}
        title={enabled ? `正在播放：${track.title}` : '开启背景音乐'}
        onClick={toggleMusic}
      >
        <span aria-hidden="true">{enabled ? '♪' : '♫'}</span>
      </button>
      <audio ref={audioRef} loop preload="auto" aria-hidden="true" />
      <div className="background-music-panel" aria-live="polite">
        <div className="background-music-header">
          <strong>{track.title}</strong>
          <button type="button" onClick={() => setPanelOpen(false)} aria-label="收起背景音乐面板">×</button>
        </div>
        <span className="background-music-mode">
          {track.kind === 'audio' ? '真实音频' : '备用合成器'} · {autoScene ? '跟随场景' : '手动选择'}
        </span>
        <p>{track.description}</p>
        {track.kind === 'audio' ? (
          <div className="background-music-credit">
            <span>{track.artist} · {track.license}</span>
            <a href={track.sourceUrl} target="_blank" rel="noreferrer">音乐来源 / 署名</a>
            <small>{track.attribution}</small>
          </div>
        ) : (
          <div className="background-music-credit">
            <span>项目内置原创备用曲</span>
            <small>浏览器无法加载外部音频时，可手动切换到这些低干扰合成曲。</small>
          </div>
        )}
        <div className="background-music-actions">
          <button type="button" onClick={() => selectRelativeTrack(-1)} aria-label="上一首背景音乐">‹</button>
          <select
            value={activeTrackKey}
            aria-label="切换背景音乐"
            onChange={(event) => selectTrack(event.target.value as TrackKey)}
          >
            {TRACKS.map((item) => (
              <option key={item.key} value={item.key}>{item.title}</option>
            ))}
          </select>
          <button type="button" onClick={() => selectRelativeTrack(1)} aria-label="下一首背景音乐">›</button>
        </div>
        <button type="button" className="background-music-auto" onClick={followScene} disabled={autoScene}>
          {autoScene ? '正在跟随当前场景' : '跟随当前场景'}
        </button>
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
