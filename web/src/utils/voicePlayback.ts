type AudioContextConstructor = typeof AudioContext;

type WebkitAudioWindow = Window & {
  webkitAudioContext?: AudioContextConstructor;
};

function voicePlaybackLog(stage: string, values: Record<string, unknown> = {}) {
  console.info('[office-tts]', `playback.${stage}`, values);
}

export type StreamingPcmPlayer = {
  push: (chunk: ArrayBuffer) => Promise<void>;
  waitUntilIdle: () => Promise<void>;
  stop: () => Promise<void>;
};

export function splitSpeechTextForRealtime(text: string, maxChars = 54): string[] {
  const normalized = text
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/`([^`]+)`/g, '$1')
    .replace(/[#>*_\-[\]]/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();
  if (!normalized) {
    return [];
  }
  const parts: string[] = [];
  let current = '';
  for (const char of normalized) {
    current += char;
    if ('。！？!?；;，,'.includes(char) || current.length >= maxChars) {
      pushSpeechPart(parts, current, maxChars);
      current = '';
    }
  }
  pushSpeechPart(parts, current, maxChars);
  return parts;
}

function pushSpeechPart(parts: string[], raw: string, maxChars: number) {
  let text = raw.trim();
  while (text.length > maxChars) {
    parts.push(text.slice(0, maxChars));
    text = text.slice(maxChars).trim();
  }
  if (text) {
    parts.push(text);
  }
}

export async function readPcmStream(stream: ReadableStream<Uint8Array>, onChunk: (chunk: ArrayBuffer) => Promise<void> | void): Promise<void> {
  const reader = stream.getReader();
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) {
        return;
      }
      if (!value || value.byteLength === 0) {
        continue;
      }
      const copy = new Uint8Array(value.byteLength);
      copy.set(value);
      await onChunk(copy.buffer as ArrayBuffer);
    }
  } finally {
    reader.releaseLock();
  }
}

export function pcm16ChunkToFloat32(chunk: ArrayBuffer): Float32Array {
  const view = new DataView(chunk);
  const samples = new Float32Array(Math.floor(view.byteLength / 2));
  for (let offset = 0, index = 0; offset + 1 < view.byteLength; offset += 2, index += 1) {
    const sample = view.getInt16(offset, true);
    samples[index] = sample < 0 ? sample / 0x8000 : sample / 0x7fff;
  }
  return samples;
}

export async function createStreamingPcmPlayer(sampleRate = 24000): Promise<StreamingPcmPlayer> {
  const AudioContextClass = window.AudioContext || (window as WebkitAudioWindow).webkitAudioContext;
  if (!AudioContextClass) {
    throw new Error('当前浏览器不支持实时语音播放');
  }
  const context = new AudioContextClass({ sampleRate });
  voicePlaybackLog('context.created', { sampleRate, state: context.state });
  if (context.state === 'suspended') {
    void context.resume()
      .then(() => voicePlaybackLog('context.resume.resolved', { state: context.state }))
      .catch((caught) => voicePlaybackLog('context.resume.failed', { message: caught instanceof Error ? caught.message : String(caught || '') }));
  }
  let nextStartTime = context.currentTime + 0.04;
  let stopped = false;
  const sources = new Set<AudioBufferSourceNode>();

  return {
    async push(chunk) {
      if (stopped || chunk.byteLength === 0) {
        return;
      }
      const samples = pcm16ChunkToFloat32(chunk);
      if (samples.length === 0) {
        return;
      }
      if (context.state === 'suspended') {
        voicePlaybackLog('context.resume.requested-on-push', { samples: samples.length });
        void context.resume()
          .then(() => voicePlaybackLog('context.resume.resolved-on-push', { state: context.state }))
          .catch((caught) => voicePlaybackLog('context.resume.failed-on-push', { message: caught instanceof Error ? caught.message : String(caught || '') }));
      }
      const buffer = context.createBuffer(1, samples.length, sampleRate);
      buffer.copyToChannel(samples as Float32Array<ArrayBuffer>, 0);
      const source = context.createBufferSource();
      source.buffer = buffer;
      source.connect(context.destination);
      source.onended = () => sources.delete(source);
      sources.add(source);
      const startAt = Math.max(context.currentTime + 0.015, nextStartTime);
      source.start(startAt);
      nextStartTime = startAt + buffer.duration;
      voicePlaybackLog('chunk.scheduled', {
        samples: samples.length,
        durationMs: Math.round(buffer.duration * 1000),
        contextState: context.state,
      });
    },
    async waitUntilIdle() {
      const delayMs = Math.max(0, (nextStartTime - context.currentTime) * 1000) + 80;
      await new Promise((resolve) => window.setTimeout(resolve, delayMs));
    },
    async stop() {
      stopped = true;
      for (const source of sources) {
        try {
          source.stop();
        } catch {
          // 已自然结束的 source 不需要额外处理。
        }
      }
      sources.clear();
      await context.close().catch(() => undefined);
    },
  };
}
