import { base64PcmToArrayBuffer, createStreamingPcmPlayer, normalizeOfficeSpeechPlaybackMode, pcm16ChunkToFloat32, readPcmStream, splitSpeechTextForRealtime } from './voicePlayback';

const pcm = new ArrayBuffer(8);
const view = new DataView(pcm);
view.setInt16(0, 0, true);
view.setInt16(2, 0x7fff, true);
view.setInt16(4, -0x8000, true);
view.setInt16(6, 0x4000, true);

const samples = pcm16ChunkToFloat32(pcm);
if (samples.length !== 4) {
  throw new Error(`PCM 转换后应保留 4 个采样点，实际 ${samples.length}`);
}
if (samples[0] !== 0) {
  throw new Error('零值 PCM 应转换为 0');
}
if (Math.abs(samples[1] - 1) > 0.0001) {
  throw new Error(`正峰值 PCM 应接近 1，实际 ${samples[1]}`);
}
if (samples[2] !== -1) {
  throw new Error(`负峰值 PCM 应转换为 -1，实际 ${samples[2]}`);
}
if (Math.abs(samples[3] - 0.5) > 0.0001) {
  throw new Error(`半幅 PCM 应接近 0.5，实际 ${samples[3]}`);
}

const decodedPcm = new Uint8Array(base64PcmToArrayBuffer('AQIDBA=='));
if (JSON.stringify(Array.from(decodedPcm)) !== JSON.stringify([1, 2, 3, 4])) {
  throw new Error(`后端推送的 base64 PCM 应解码为原始字节，实际 ${JSON.stringify(Array.from(decodedPcm))}`);
}

if (normalizeOfficeSpeechPlaybackMode('interrupt') !== 'interrupt') {
  throw new Error('秘书语音应支持打断当前播报');
}
if (normalizeOfficeSpeechPlaybackMode('queue') !== 'queue' || normalizeOfficeSpeechPlaybackMode('unknown') !== 'queue') {
  throw new Error('秘书语音默认应使用排队播报');
}

const stream = new ReadableStream<Uint8Array>({
  start(controller) {
    controller.enqueue(new Uint8Array([1, 2]));
    controller.enqueue(new Uint8Array([3, 4, 5]));
    controller.close();
  },
});
const chunks: number[][] = [];
await readPcmStream(stream, async (chunk) => {
  chunks.push(Array.from(new Uint8Array(chunk)));
});
if (JSON.stringify(chunks) !== JSON.stringify([[1, 2], [3, 4, 5]])) {
  throw new Error(`流式播放应逐块处理响应，实际 ${JSON.stringify(chunks)}`);
}

const speechParts = splitSpeechTextForRealtime('第一句很短。第二句也很短！第三句会继续排队播放，但不应该挡住第一句。');
if (speechParts.length < 2 || speechParts[0] !== '第一句很短。') {
  throw new Error(`秘书语音应按句子拆分并优先播放第一句，实际 ${JSON.stringify(speechParts)}`);
}

const shortOpeningSpeechParts = splitSpeechTextForRealtime('好嘞，讲个短的。有个程序员养了一只猫，猫每天趴在他键盘上睡觉。');
if (shortOpeningSpeechParts[0] !== '好嘞，讲个短的。') {
  throw new Error(`秘书语音不能把过短开头单独拆成一段，实际 ${JSON.stringify(shortOpeningSpeechParts)}`);
}

const longSpeechParts = splitSpeechTextForRealtime('这是一段没有标点但是很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长的秘书回复');
if (longSpeechParts.length < 2 || longSpeechParts[0].length > 54) {
  throw new Error(`无标点长文本也应按长度切片，实际 ${JSON.stringify(longSpeechParts)}`);
}

const originalWindow = globalThis.window;
(globalThis as unknown as { window: unknown }).window = {
  AudioContext: class {
    state = 'suspended';
    currentTime = 0;
    destination = {};

    resume() {
      return new Promise<void>(() => undefined);
    }

    close() {
      return Promise.resolve();
    }

    createBuffer() {
      throw new Error('本测试不应创建音频 buffer');
    }

    createBufferSource() {
      throw new Error('本测试不应创建音频 source');
    }
  } as unknown as typeof AudioContext,
};
const playerResult = await Promise.race([
  createStreamingPcmPlayer(24000).then(() => 'resolved'),
  new Promise((resolve) => setTimeout(() => resolve('timeout'), 30)),
]);
(globalThis as unknown as { window: unknown }).window = originalWindow;
if (playerResult !== 'resolved') {
  throw new Error('实时播放器不能等待浏览器自动播放解锁，否则会一直显示正在生成');
}

const scheduledSamples: number[][] = [];
(globalThis as unknown as { window: unknown }).window = {
  AudioContext: class {
    state = 'running';
    currentTime = 0;
    destination = {};

    resume() {
      return Promise.resolve();
    }

    close() {
      return Promise.resolve();
    }

    createBuffer(_channels: number, length: number, sampleRate: number) {
      return {
        duration: length / sampleRate,
        copyToChannel(samples: Float32Array) {
          scheduledSamples.push(Array.from(samples));
        },
      };
    }

    createBufferSource() {
      return {
        buffer: null,
        onended: null,
        connect() {},
        start() {},
        stop() {},
      };
    }
  } as unknown as typeof AudioContext,
};
const oddChunkPlayer = await createStreamingPcmPlayer(1000);
await oddChunkPlayer.push(new Uint8Array([0x01]).buffer);
await oddChunkPlayer.push(new Uint8Array([0x00, 0x02, 0x00]).buffer);
await oddChunkPlayer.stop();
(globalThis as unknown as { window: unknown }).window = originalWindow;
if (scheduledSamples.length !== 1 || scheduledSamples[0].length !== 2) {
  throw new Error(`PCM16 播放器必须跨 chunk 保留半个采样点，实际 ${JSON.stringify(scheduledSamples)}`);
}
