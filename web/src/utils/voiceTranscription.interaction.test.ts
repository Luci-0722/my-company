// @ts-nocheck
import { PauseVoiceSegmenter, isEmptyVoiceInputError, isVoiceStartAbortError, pcm16ChunkFromFloat32, startStreamingVoiceTranscription, submitTranscribedVoice, voiceInputMeterLevel, wavBlobFromFloat32Chunks } from './voiceTranscription';

const pcm = pcm16ChunkFromFloat32(new Float32Array([0.5, 0.5, 0.5, -0.5, -0.5, -0.5]), 48000);
const pcmView = new DataView(pcm);
if (pcm.byteLength !== 4 || pcmView.getInt16(0, true) <= 0 || pcmView.getInt16(2, true) >= 0) {
  throw new Error('实时语音必须下采样为 16kHz 单声道 PCM16 小端数据');
}

const wav = wavBlobFromFloat32Chunks([new Float32Array([0, 0.5, -0.5])], 48000);
if (wav.type !== 'audio/wav') {
  throw new Error('录音编码应输出 audio/wav');
}
if (wav.size <= 44) {
  throw new Error('WAV 内容应包含文件头和音频数据');
}

const submitted: string[] = [];
const text = await submitTranscribedVoice(
  new Blob(['voice'], { type: 'audio/wav' }),
  async () => '  请秘书安排明天上午的会  ',
  async (value) => {
    submitted.push(value);
  },
);
if (text !== '请秘书安排明天上午的会') {
  throw new Error(`转写文本应被 trim，实际为 ${text}`);
}
if (submitted.join('|') !== '请秘书安排明天上午的会') {
  throw new Error(`转写成功后应自动发送，实际发送 ${submitted.join('|')}`);
}

let emptyRejected = false;
try {
  await submitTranscribedVoice(
    new Blob(['voice'], { type: 'audio/wav' }),
    async () => '   ',
    async () => {
      throw new Error('空转写不应发送');
    },
  );
} catch (caught) {
  emptyRejected = caught instanceof Error && caught.message.includes('没有识别到语音内容');
}
if (!emptyRejected) {
  throw new Error('空转写结果应给出中文错误');
}

if (!isEmptyVoiceInputError(new Error('没有识别到语音内容')) || !isEmptyVoiceInputError(new Error('没有录到语音内容'))) {
  throw new Error('空语音错误应被识别为轻量提醒');
}
if (isEmptyVoiceInputError(new Error('请允许 NoCode 使用麦克风后再发送语音'))) {
  throw new Error('麦克风授权失败仍应按错误弹窗处理');
}

const segmenter = new PauseVoiceSegmenter({
  speechStartMs: 80,
  silenceEndMs: 120,
  speechThreshold: 0.03,
  silenceThreshold: 0.015,
  preRollMs: 40,
  maxDurationMs: 2000,
});
const sampleRate = 1000;
const events = [
  ...segmenter.push(new Float32Array(40).fill(0), sampleRate),
  ...segmenter.push(new Float32Array(40).fill(0.08), sampleRate),
  ...segmenter.push(new Float32Array(40).fill(0.08), sampleRate),
  ...segmenter.push(new Float32Array(40).fill(0), sampleRate),
  ...segmenter.push(new Float32Array(40).fill(0), sampleRate),
  ...segmenter.push(new Float32Array(40).fill(0), sampleRate),
];
if (events.filter((event) => event.type === 'speechStart').length !== 1) {
  throw new Error(`停顿检测应在连续语音后触发开始，实际事件 ${JSON.stringify(events)}`);
}
const segment = events.find((event) => event.type === 'speechEnd');
if (!segment || segment.chunks.length < 4) {
  throw new Error(`停顿检测应在说话后静音自动输出包含预录音的片段，实际事件 ${JSON.stringify(events)}`);
}

const noisyPauseSegmenter = new PauseVoiceSegmenter({
  speechStartMs: 80,
  silenceEndMs: 120,
  speechThreshold: 0.03,
  silenceThreshold: 0.015,
  preRollMs: 40,
  maxDurationMs: 2000,
});
const noisyPauseEvents = [
  ...noisyPauseSegmenter.push(new Float32Array(40).fill(0.08), sampleRate),
  ...noisyPauseSegmenter.push(new Float32Array(40).fill(0.08), sampleRate),
  ...noisyPauseSegmenter.push(new Float32Array(40).fill(0.02), sampleRate),
  ...noisyPauseSegmenter.push(new Float32Array(40).fill(0.02), sampleRate),
  ...noisyPauseSegmenter.push(new Float32Array(40).fill(0.02), sampleRate),
];
if (!noisyPauseEvents.some((event) => event.type === 'speechEnd')) {
  throw new Error(`常开收音不能要求绝对静音，低于说话阈值的停顿也应自动结束，实际事件 ${JSON.stringify(noisyPauseEvents)}`);
}

const silentLevel = voiceInputMeterLevel(new Float32Array([0, 0, 0]));
const speakingLevel = voiceInputMeterLevel(new Float32Array([0.06, -0.06, 0.06]));
const louderLevel = voiceInputMeterLevel(new Float32Array([0.25, -0.25, 0.25]));
if (silentLevel !== 0) {
  throw new Error(`静音波纹强度应为 0，实际 ${silentLevel}`);
}
if (!(speakingLevel > silentLevel && louderLevel > speakingLevel && louderLevel <= 1)) {
  throw new Error(`波纹强度应随输入音量增加并限制在 1 内，实际 ${JSON.stringify({ silentLevel, speakingLevel, louderLevel })}`);
}

if (!isVoiceStartAbortError(new DOMException('语音输入已取消', 'AbortError')) || isVoiceStartAbortError(new Error('实时语音连接失败'))) {
  throw new Error('语音启动取消必须与真实运行错误区分');
}

async function verifyPendingVoiceStartCanBeCancelled() {
  const originalNavigator = Object.getOwnPropertyDescriptor(globalThis, 'navigator');
  const originalWindow = Object.getOwnPropertyDescriptor(globalThis, 'window');
  const originalWebSocket = Object.getOwnPropertyDescriptor(globalThis, 'WebSocket');
  let trackStopped = false;
  let contextResumed = false;
  let contextClosed = false;
  let socketClosed = false;
  let socketInstance;
  let processorInstance;
  let latestLevel = 0;

  class FakeWebSocket {
    static OPEN = 1;
    readyState = 0;
    binaryType = '';
    listeners = new Map();
    constructor() {
      socketInstance = this;
    }
    addEventListener(type, listener) {
      const listeners = this.listeners.get(type) || [];
      listeners.push(listener);
      this.listeners.set(type, listeners);
    }
    removeEventListener(type, listener) {
      this.listeners.set(type, (this.listeners.get(type) || []).filter((item) => item !== listener));
    }
    send() {}
    close() {
      socketClosed = true;
      this.readyState = 3;
    }
  }

  class FakeAudioContext {
    state = 'suspended';
    sampleRate = 48000;
    destination = {};
    createMediaStreamSource() {
      return { connect() {}, disconnect() {} };
    }
    createScriptProcessor() {
      processorInstance = { onaudioprocess: null, connect() {}, disconnect() {} };
      return processorInstance;
    }
    createGain() {
      return { gain: { value: 1 }, connect() {}, disconnect() {} };
    }
    async resume() {
      contextResumed = true;
      this.state = 'running';
    }
    async close() {
      contextClosed = true;
      this.state = 'closed';
    }
  }

  try {
    Object.defineProperty(globalThis, 'navigator', {
      configurable: true,
      value: { mediaDevices: { getUserMedia: async () => ({ getTracks: () => [{ stop: () => { trackStopped = true; } }] }) } },
    });
    Object.defineProperty(globalThis, 'window', {
      configurable: true,
      value: { AudioContext: FakeAudioContext, clearTimeout, setTimeout },
    });
    Object.defineProperty(globalThis, 'WebSocket', { configurable: true, value: FakeWebSocket });

    const controller = new AbortController();
    const pending = startStreamingVoiceTranscription('ws://voice.test', {
      onText: () => undefined,
      onLevel: (level) => { latestLevel = Math.max(latestLevel, level); },
      signal: controller.signal,
    });
    for (let index = 0; index < 8 && !socketInstance; index += 1) {
      await Promise.resolve();
    }
    for (let index = 0; index < 4 && !processorInstance?.onaudioprocess; index += 1) {
      await Promise.resolve();
    }
    processorInstance?.onaudioprocess?.({
      inputBuffer: { getChannelData: () => new Float32Array([0.2, -0.2, 0.2]) },
    });
    controller.abort();
    const caught = await pending.then(() => null, (error) => error);
    if (!isVoiceStartAbortError(caught) || !trackStopped || !contextResumed || !contextClosed || !socketClosed) {
      throw new Error(`启动中停止必须立即释放麦克风、音频上下文和连接：${JSON.stringify({ trackStopped, contextResumed, contextClosed, socketClosed })}`);
    }
    if (!(latestLevel > 0)) {
      throw new Error('实时连接尚未建立时，本地麦克风音量也必须驱动波纹');
    }
  } finally {
    if (originalNavigator) Object.defineProperty(globalThis, 'navigator', originalNavigator);
    else delete globalThis.navigator;
    if (originalWindow) Object.defineProperty(globalThis, 'window', originalWindow);
    else delete globalThis.window;
    if (originalWebSocket) Object.defineProperty(globalThis, 'WebSocket', originalWebSocket);
    else delete globalThis.WebSocket;
  }
}

await verifyPendingVoiceStartCanBeCancelled();
