import { isEmptyVoiceInputError, submitTranscribedVoice, wavBlobFromFloat32Chunks } from './voiceTranscription';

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
