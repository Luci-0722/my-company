type AudioContextConstructor = typeof AudioContext;

type WebkitAudioWindow = Window & {
  webkitAudioContext?: AudioContextConstructor;
};

export type VoiceRecordingSession = {
  stop: () => Promise<Blob>;
  cancel: () => void;
};

export type StreamingVoiceSession = {
  stop: () => Promise<string>;
  cancel: () => void;
};

export type StreamingVoiceOptions = {
  onText: (text: string, final: boolean) => void;
  onError?: (error: Error) => void;
  onLevel?: (level: number) => void;
  signal?: AbortSignal;
};

export type VoiceRecordingOptions = {
  onLevel?: (level: number) => void;
};

export type PauseVoiceSegmentEvent =
  | { type: 'speechStart' }
  | { type: 'speechEnd'; chunks: Float32Array[] };

export type PauseVoiceSegmenterOptions = {
  speechStartMs?: number;
  silenceEndMs?: number;
  speechThreshold?: number;
  silenceThreshold?: number;
  preRollMs?: number;
  maxDurationMs?: number;
};

export type AlwaysOnVoiceSession = {
  cancel: () => void;
};

const DEFAULT_PAUSE_VOICE_OPTIONS = {
  speechStartMs: 180,
  silenceEndMs: 900,
  speechThreshold: 0.02,
  silenceThreshold: 0.012,
  preRollMs: 300,
  maxDurationMs: 20000,
};

export function isEmptyVoiceInputError(caught: unknown) {
  const message = caught instanceof Error ? caught.message : String(caught || '');
  return message.includes('没有识别到语音内容') || message.includes('没有录到语音内容');
}

export async function submitTranscribedVoice(
  audio: Blob,
  transcribe: (audio: Blob) => Promise<string>,
  submit: (text: string) => Promise<void>,
): Promise<string> {
  const text = (await transcribe(audio)).trim();
  if (!text) {
    throw new Error('没有识别到语音内容');
  }
  await submit(text);
  return text;
}

export async function startWavVoiceRecording(options: VoiceRecordingOptions = {}): Promise<VoiceRecordingSession> {
  const mediaDevices = navigator.mediaDevices;
  if (!mediaDevices?.getUserMedia) {
    throw new Error('当前浏览器不支持麦克风录音');
  }
  const AudioContextClass = window.AudioContext || (window as WebkitAudioWindow).webkitAudioContext;
  if (!AudioContextClass) {
    throw new Error('当前浏览器不支持语音录制');
  }

  let stream: MediaStream;
  try {
    stream = await mediaDevices.getUserMedia({ audio: true });
  } catch {
    throw new Error('请允许 NoCode 使用麦克风后再发送语音');
  }

  const context = new AudioContextClass();
  const source = context.createMediaStreamSource(stream);
  const processor = context.createScriptProcessor(4096, 1, 1);
  const mute = context.createGain();
  const chunks: Float32Array[] = [];
  let stopped = false;

  mute.gain.value = 0;
  processor.onaudioprocess = (event) => {
    if (stopped) {
      return;
    }
    const input = event.inputBuffer.getChannelData(0);
    options.onLevel?.(voiceInputMeterLevel(input));
    chunks.push(new Float32Array(input));
  };
  source.connect(processor);
  processor.connect(mute);
  mute.connect(context.destination);

  function cleanup() {
    if (stopped) {
      return;
    }
    stopped = true;
    source.disconnect();
    processor.disconnect();
    mute.disconnect();
    stream.getTracks().forEach((track) => track.stop());
  }

  return {
    async stop() {
      cleanup();
      await context.close().catch(() => undefined);
      const blob = wavBlobFromFloat32Chunks(chunks, context.sampleRate || 48000);
      if (blob.size <= 44) {
        throw new Error('没有录到语音内容');
      }
      return blob;
    },
    cancel() {
      cleanup();
      void context.close().catch(() => undefined);
    },
  };
}

export async function startStreamingVoiceTranscription(
  socketURL: string,
  options: StreamingVoiceOptions,
): Promise<StreamingVoiceSession> {
  throwIfVoiceStartAborted(options.signal);
  const mediaDevices = navigator.mediaDevices;
  if (!mediaDevices?.getUserMedia) {
    throw new Error('当前浏览器不支持麦克风录音');
  }
  const AudioContextClass = window.AudioContext || (window as WebkitAudioWindow).webkitAudioContext;
  if (!AudioContextClass || typeof WebSocket === 'undefined') {
    throw new Error('当前浏览器不支持实时语音输入');
  }

  let stream: MediaStream;
  try {
    stream = await mediaDevices.getUserMedia({
      audio: {
        echoCancellation: true,
        noiseSuppression: true,
        autoGainControl: true,
      },
    });
  } catch {
    throwIfVoiceStartAborted(options.signal);
    throw new Error('请允许 NoCode 使用麦克风后再发送语音');
  }

  if (options.signal?.aborted) {
    stream.getTracks().forEach((track) => track.stop());
    throw voiceStartAbortError();
  }

  const context = new AudioContextClass();
  const source = context.createMediaStreamSource(stream);
  const processor = context.createScriptProcessor(2048, 1, 1);
  const mute = context.createGain();
  mute.gain.value = 0;
  const socket = new WebSocket(socketURL);
  let stopped = false;
  let settled = false;
  let finalText = '';
  let outcomeError: Error | null = null;
  let resolveOutcome: () => void = () => undefined;
  const outcome = new Promise<void>((resolve) => {
    resolveOutcome = resolve;
  });

  function settle(error?: Error) {
    if (settled) return;
    settled = true;
    outcomeError = error ?? null;
    resolveOutcome();
  }

  function cleanupCapture() {
    if (stopped) return;
    stopped = true;
    processor.onaudioprocess = null;
    source.disconnect();
    processor.disconnect();
    mute.disconnect();
    stream.getTracks().forEach((track) => track.stop());
    options.onLevel?.(0);
    void context.close().catch(() => undefined);
  }

  socket.binaryType = 'arraybuffer';
  socket.onmessage = (event) => {
    if (typeof event.data !== 'string') return;
    let message: { type?: string; text?: string; message?: string; final?: boolean };
    try {
      message = JSON.parse(event.data) as typeof message;
    } catch {
      return;
    }
    if (message.type === 'transcript') {
      finalText = (message.text || '').trim();
      options.onText(finalText, Boolean(message.final));
      return;
    }
    if (message.type === 'done') {
      finalText = (message.text || finalText).trim();
      settle();
      return;
    }
    if (message.type === 'error') {
      const error = new Error(message.message || '实时语音识别失败，请稍后重试');
      cleanupCapture();
      options.onError?.(error);
      settle(error);
    }
  };
  socket.onerror = () => {
    const error = new Error('实时语音连接失败，请稍后重试');
    cleanupCapture();
    options.onError?.(error);
    settle(error);
  };
  socket.onclose = () => {
    if (!settled) {
      const error = new Error('实时语音连接已断开，请重试');
      cleanupCapture();
      options.onError?.(error);
      settle(error);
    }
  };

  processor.onaudioprocess = (event) => {
    if (stopped) return;
    const input = event.inputBuffer.getChannelData(0);
    options.onLevel?.(voiceInputMeterLevel(input));
    if (socket.readyState !== WebSocket.OPEN) return;
    const pcm = pcm16ChunkFromFloat32(input, context.sampleRate || 48000);
    if (pcm.byteLength > 0) socket.send(pcm);
  };

  try {
    source.connect(processor);
    processor.connect(mute);
    mute.connect(context.destination);
    if (context.state === 'suspended') {
      await context.resume();
    }
    throwIfVoiceStartAborted(options.signal);
    if (context.state !== 'running') {
      throw new Error('麦克风未能启动，请重试');
    }
    await waitForVoiceSocket(socket, options.signal);
  } catch (caught) {
    cleanupCapture();
    socket.close();
    throw caught;
  }

  return {
    async stop() {
      cleanupCapture();
      if (socket.readyState === WebSocket.OPEN) {
        socket.send(JSON.stringify({ type: 'stop' }));
      } else if (!settled) {
        settle(new Error('实时语音连接已断开，请重试'));
      }
      const finishTimeout = window.setTimeout(() => {
        settle(new Error('语音转写收尾超时，请重试'));
        socket.close();
      }, 15000);
      await outcome;
      window.clearTimeout(finishTimeout);
      socket.close();
      if (outcomeError) throw outcomeError;
      if (!finalText) throw new Error('没有识别到语音内容');
      return finalText;
    },
    cancel() {
      cleanupCapture();
      if (socket.readyState === WebSocket.OPEN) {
        socket.send(JSON.stringify({ type: 'cancel' }));
      }
      settle(new Error('语音输入已取消'));
      socket.close();
    },
  };
}

function voiceStartAbortError() {
  return new DOMException('语音输入已取消', 'AbortError');
}

function throwIfVoiceStartAborted(signal?: AbortSignal) {
  if (signal?.aborted) {
    throw voiceStartAbortError();
  }
}

export function isVoiceStartAbortError(caught: unknown) {
  return caught instanceof DOMException && caught.name === 'AbortError';
}

function waitForVoiceSocket(socket: WebSocket, signal?: AbortSignal) {
  return new Promise<void>((resolve, reject) => {
    if (signal?.aborted) {
      reject(voiceStartAbortError());
      return;
    }
    if (socket.readyState === WebSocket.OPEN) {
      resolve();
      return;
    }
    const timeout = window.setTimeout(() => {
      cleanup();
      reject(new Error('实时语音连接超时，请重试'));
    }, 8000);
    const handleOpen = () => {
      cleanup();
      resolve();
    };
    const handleError = () => {
      cleanup();
      reject(new Error('实时语音连接失败，请稍后重试'));
    };
    const handleAbort = () => {
      cleanup();
      reject(voiceStartAbortError());
    };
    const cleanup = () => {
      window.clearTimeout(timeout);
      socket.removeEventListener('open', handleOpen);
      socket.removeEventListener('error', handleError);
      signal?.removeEventListener('abort', handleAbort);
    };
    socket.addEventListener('open', handleOpen);
    socket.addEventListener('error', handleError);
    signal?.addEventListener('abort', handleAbort, { once: true });
  });
}

export function pcm16ChunkFromFloat32(input: Float32Array, inputSampleRate: number) {
  const samples = resampleFloat32(input, inputSampleRate, 16000);
  const buffer = new ArrayBuffer(samples.length * 2);
  const view = new DataView(buffer);
  for (let index = 0; index < samples.length; index += 1) {
    const clamped = Math.max(-1, Math.min(1, samples[index]));
    view.setInt16(index * 2, clamped < 0 ? clamped * 0x8000 : clamped * 0x7fff, true);
  }
  return buffer;
}

export class PauseVoiceSegmenter {
  private readonly options: Required<PauseVoiceSegmenterOptions>;
  private preRollChunks: Array<{ chunk: Float32Array; durationMs: number }> = [];
  private preRollMs = 0;
  private voiceStartMs = 0;
  private silenceMs = 0;
  private recordingMs = 0;
  private recording = false;
  private recordingChunks: Float32Array[] = [];

  constructor(options: PauseVoiceSegmenterOptions = {}) {
    this.options = {
      ...DEFAULT_PAUSE_VOICE_OPTIONS,
      ...options,
    };
  }

  push(samples: Float32Array, sampleRate: number): PauseVoiceSegmentEvent[] {
    if (samples.length === 0 || sampleRate <= 0) {
      return [];
    }
    const chunk = new Float32Array(samples);
    const durationMs = (chunk.length / sampleRate) * 1000;
    const level = rms(chunk);
    const events: PauseVoiceSegmentEvent[] = [];

    if (!this.recording) {
      this.pushPreRoll(chunk, durationMs);
      if (level >= this.options.speechThreshold) {
        this.voiceStartMs += durationMs;
      } else {
        this.voiceStartMs = 0;
      }
      if (this.voiceStartMs >= this.options.speechStartMs) {
        this.recording = true;
        this.recordingChunks = this.preRollChunks.map((item) => new Float32Array(item.chunk));
        this.recordingMs = this.preRollMs;
        this.silenceMs = 0;
        events.push({ type: 'speechStart' });
      }
      return events;
    }

    this.recordingChunks.push(chunk);
    this.recordingMs += durationMs;
    const pauseThreshold = Math.max(this.options.silenceThreshold, this.options.speechThreshold);
    if (level < pauseThreshold) {
      this.silenceMs += durationMs;
    } else {
      this.silenceMs = 0;
    }
    if (this.silenceMs >= this.options.silenceEndMs || this.recordingMs >= this.options.maxDurationMs) {
      events.push({ type: 'speechEnd', chunks: this.recordingChunks.map((item) => new Float32Array(item)) });
      this.resetRecording();
    }
    return events;
  }

  reset() {
    this.preRollChunks = [];
    this.preRollMs = 0;
    this.voiceStartMs = 0;
    this.resetRecording();
  }

  private pushPreRoll(chunk: Float32Array, durationMs: number) {
    this.preRollChunks.push({ chunk, durationMs });
    this.preRollMs += durationMs;
    while (this.preRollMs > this.options.preRollMs && this.preRollChunks.length > 1) {
      const removed = this.preRollChunks.shift();
      if (removed) {
        this.preRollMs -= removed.durationMs;
      }
    }
  }

  private resetRecording() {
    this.recording = false;
    this.recordingChunks = [];
    this.recordingMs = 0;
    this.silenceMs = 0;
    this.voiceStartMs = 0;
    this.preRollChunks = [];
    this.preRollMs = 0;
  }
}

export async function startAlwaysOnVoiceDetection(options: {
  onSpeechStart?: () => void;
  onSegment: (audio: Blob) => Promise<void> | void;
  shouldSuspend?: () => boolean;
  onError?: (error: unknown) => void;
  onLevel?: (level: number) => void;
}): Promise<AlwaysOnVoiceSession> {
  const mediaDevices = navigator.mediaDevices;
  if (!mediaDevices?.getUserMedia) {
    throw new Error('当前浏览器不支持麦克风录音');
  }
  const AudioContextClass = window.AudioContext || (window as WebkitAudioWindow).webkitAudioContext;
  if (!AudioContextClass) {
    throw new Error('当前浏览器不支持语音录制');
  }

  let stream: MediaStream;
  try {
    stream = await mediaDevices.getUserMedia({
      audio: {
        echoCancellation: true,
        noiseSuppression: true,
        autoGainControl: true,
      },
    });
  } catch {
    throw new Error('请允许 NoCode 使用麦克风后再使用常开语音');
  }

  const context = new AudioContextClass();
  const source = context.createMediaStreamSource(stream);
  const processor = context.createScriptProcessor(2048, 1, 1);
  const mute = context.createGain();
  const segmenter = new PauseVoiceSegmenter();
  let stopped = false;
  let submitting = false;

  mute.gain.value = 0;
  processor.onaudioprocess = (event) => {
    if (stopped) {
      return;
    }
    if (submitting || options.shouldSuspend?.()) {
      segmenter.reset();
      options.onLevel?.(0);
      return;
    }
    const input = event.inputBuffer.getChannelData(0);
    options.onLevel?.(voiceInputMeterLevel(input));
    const events = segmenter.push(input, context.sampleRate || 48000);
    for (const item of events) {
      if (item.type === 'speechStart') {
        options.onSpeechStart?.();
        continue;
      }
      submitting = true;
      const audio = wavBlobFromFloat32Chunks(item.chunks, context.sampleRate || 48000);
      Promise.resolve(options.onSegment(audio))
        .catch((error) => options.onError?.(error))
        .finally(() => {
          submitting = false;
        });
    }
  };
  source.connect(processor);
  processor.connect(mute);
  mute.connect(context.destination);

  function cleanup() {
    if (stopped) {
      return;
    }
    stopped = true;
    source.disconnect();
    processor.disconnect();
    mute.disconnect();
    stream.getTracks().forEach((track) => track.stop());
  }

  return {
    cancel() {
      cleanup();
      void context.close().catch(() => undefined);
    },
  };
}

export function wavBlobFromFloat32Chunks(chunks: Float32Array[], inputSampleRate: number): Blob {
  const merged = mergeFloat32Chunks(chunks);
  const samples = resampleFloat32(merged, inputSampleRate, 16000);
  const wav = encodePCM16Wav(samples, 16000);
  return new Blob([wav], { type: 'audio/wav' });
}

function mergeFloat32Chunks(chunks: Float32Array[]) {
  const total = chunks.reduce((sum, chunk) => sum + chunk.length, 0);
  const merged = new Float32Array(total);
  let offset = 0;
  for (const chunk of chunks) {
    merged.set(chunk, offset);
    offset += chunk.length;
  }
  return merged;
}

function rms(samples: Float32Array) {
  let sum = 0;
  for (const sample of samples) {
    sum += sample * sample;
  }
  return Math.sqrt(sum / samples.length);
}

export function voiceInputMeterLevel(samples: Float32Array) {
  if (samples.length === 0) {
    return 0;
  }
  return Math.max(0, Math.min(1, rms(samples) * 8));
}

function resampleFloat32(input: Float32Array, inputSampleRate: number, outputSampleRate: number) {
  if (input.length === 0 || inputSampleRate <= 0 || inputSampleRate === outputSampleRate) {
    return input;
  }
  const ratio = inputSampleRate / outputSampleRate;
  const outputLength = Math.max(1, Math.round(input.length / ratio));
  const output = new Float32Array(outputLength);
  for (let index = 0; index < outputLength; index += 1) {
    const sourceIndex = index * ratio;
    const left = Math.floor(sourceIndex);
    const right = Math.min(left + 1, input.length - 1);
    const weight = sourceIndex - left;
    output[index] = input[left] * (1 - weight) + input[right] * weight;
  }
  return output;
}

function encodePCM16Wav(samples: Float32Array, sampleRate: number) {
  const bytesPerSample = 2;
  const dataSize = samples.length * bytesPerSample;
  const buffer = new ArrayBuffer(44 + dataSize);
  const view = new DataView(buffer);

  writeASCII(view, 0, 'RIFF');
  view.setUint32(4, 36 + dataSize, true);
  writeASCII(view, 8, 'WAVE');
  writeASCII(view, 12, 'fmt ');
  view.setUint32(16, 16, true);
  view.setUint16(20, 1, true);
  view.setUint16(22, 1, true);
  view.setUint32(24, sampleRate, true);
  view.setUint32(28, sampleRate * bytesPerSample, true);
  view.setUint16(32, bytesPerSample, true);
  view.setUint16(34, 16, true);
  writeASCII(view, 36, 'data');
  view.setUint32(40, dataSize, true);

  let offset = 44;
  for (const sample of samples) {
    const clamped = Math.max(-1, Math.min(1, sample));
    view.setInt16(offset, clamped < 0 ? clamped * 0x8000 : clamped * 0x7fff, true);
    offset += bytesPerSample;
  }
  return buffer;
}

function writeASCII(view: DataView, offset: number, value: string) {
  for (let index = 0; index < value.length; index += 1) {
    view.setUint8(offset + index, value.charCodeAt(index));
  }
}
