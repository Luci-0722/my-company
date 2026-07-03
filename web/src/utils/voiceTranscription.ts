type AudioContextConstructor = typeof AudioContext;

type WebkitAudioWindow = Window & {
  webkitAudioContext?: AudioContextConstructor;
};

export type VoiceRecordingSession = {
  stop: () => Promise<Blob>;
  cancel: () => void;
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

export async function startWavVoiceRecording(): Promise<VoiceRecordingSession> {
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
    chunks.push(new Float32Array(event.inputBuffer.getChannelData(0)));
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
