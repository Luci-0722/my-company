import { pcm16ChunkToFloat32, readPcmStream } from './voicePlayback';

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
