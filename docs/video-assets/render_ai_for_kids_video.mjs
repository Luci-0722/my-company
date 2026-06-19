import { readFile, writeFile, mkdir } from 'node:fs/promises';
import { spawnSync } from 'node:child_process';
import { resolve } from 'node:path';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';

const SCRIPT_DIR = resolve(fileURLToPath(import.meta.url), '..');
const ROOT = resolve(SCRIPT_DIR, '../..');
const requireFromWeb = createRequire(resolve(ROOT, 'web/package.json'));
const { chromium } = requireFromWeb('playwright');
const OUT_DIR = resolve(ROOT, 'tmp/ai-kids-video');
const DOCS_DIR = resolve(ROOT, 'docs');
const SCRIPT_PATH = resolve(DOCS_DIR, 'video-assets/ai_for_kids_explainer_narration.txt');
const AIFF_PATH = resolve(OUT_DIR, 'ai_for_kids_explainer.aiff');
const WAV_PATH = resolve(OUT_DIR, 'ai_for_kids_explainer.wav');
const WEBM_PATH = resolve(DOCS_DIR, 'ai_for_kids_explainer.webm');
const MP4_PATH = resolve(DOCS_DIR, 'ai_for_kids_explainer.mp4');

await mkdir(OUT_DIR, { recursive: true });

const narration = await readFile(SCRIPT_PATH, 'utf8');

function run(command, args) {
  const result = spawnSync(command, args, { stdio: 'inherit' });
  if (result.status !== 0) {
    throw new Error(`${command} 执行失败`);
  }
}

function audioDurationSeconds(path) {
  const result = spawnSync('/usr/bin/afinfo', [path], { encoding: 'utf8' });
  if (result.status !== 0) {
    throw new Error('读取音频时长失败');
  }
  const match = result.stdout.match(/estimated duration: ([0-9.]+) sec/);
  if (!match) {
    throw new Error('无法解析音频时长');
  }
  return Number(match[1]);
}

run('/usr/bin/say', ['-v', 'Tingting', '-r', '175', '-o', AIFF_PATH, narration]);
run('/usr/bin/afconvert', ['-f', 'WAVE', '-d', 'LEI16', AIFF_PATH, WAV_PATH]);
const wavDuration = audioDurationSeconds(WAV_PATH);
const wavDataUrl = `data:audio/wav;base64,${(await readFile(WAV_PATH)).toString('base64')}`;

const browser = await chromium.launch({
  headless: true,
  executablePath: '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
});

const page = await browser.newPage({ viewport: { width: 1280, height: 720 }, deviceScaleFactor: 1 });
page.on('console', (message) => console.log(`[browser] ${message.text()}`));
await page.goto('about:blank');

const renderSeconds = process.env.VIDEO_SECONDS ? Number(process.env.VIDEO_SECONDS) : wavDuration;
const videoResult = await page.evaluate(async ({ wavDataUrl, wavDuration, renderSeconds }) => {
  const width = 1280;
  const height = 720;
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  document.body.style.margin = '0';
  document.body.style.background = '#0a3f32';
  document.body.appendChild(canvas);

  const ctx = canvas.getContext('2d');
  const audioContext = new AudioContext();
  console.log('开始解码音频');
  const audioBytes = await fetch(wavDataUrl).then((response) => response.arrayBuffer());
  const audioBuffer = await audioContext.decodeAudioData(audioBytes);
  console.log(`音频解码完成：${audioBuffer.duration.toFixed(2)} 秒`);
  const source = audioContext.createBufferSource();
  source.buffer = audioBuffer;
  const destination = audioContext.createMediaStreamDestination();
  source.connect(destination);

  const videoStream = canvas.captureStream(30);
  const mixedStream = new MediaStream([
    ...videoStream.getVideoTracks(),
    ...destination.stream.getAudioTracks(),
  ]);

  const preferredMime = MediaRecorder.isTypeSupported('video/mp4;codecs=avc1.42E01E,mp4a.40.2')
    ? 'video/mp4;codecs=avc1.42E01E,mp4a.40.2'
    : 'video/webm;codecs=vp9,opus';
  const recorder = new MediaRecorder(mixedStream, {
    mimeType: preferredMime,
    videoBitsPerSecond: 5000000,
    audioBitsPerSecond: 128000,
  });
  console.log(`MediaRecorder 状态：${recorder.state}`);
  const chunks = [];
  recorder.ondataavailable = (event) => {
    if (event.data.size > 0) chunks.push(event.data);
  };

  const slides = [
    {
      at: 0,
      wind: '東',
      title: '给孩子的 AI 入门课',
      subtitle: '像摸牌一样，一张一张认识 AI',
      tiles: ['中', '發', '東', 'AI'],
      bullets: ['会找规律', '会生成内容', '需要人来判断'],
    },
    {
      at: .13,
      wind: '一',
      title: 'AI 不是魔法',
      subtitle: '它是会观察例子、寻找规律的工具',
      tiles: ['图', '文', '声', '数'],
      bullets: ['判断', '分类', '预测', '生成'],
    },
    {
      at: .28,
      wind: '二',
      title: '机器学习',
      subtitle: '先看很多例子，再根据反馈调整判断',
      tiles: ['数', '据', '训', '练'],
      bullets: ['数据要可靠', '例子要丰富', '偏见会被学进去'],
    },
    {
      at: .43,
      wind: '三',
      title: '生成式 AI',
      subtitle: '能帮忙创作，也可能把错误说得像真的',
      tiles: ['问', '查', '讲', '证'],
      bullets: ['适合头脑风暴', '适合解释概念', '不适合代写作业'],
    },
    {
      at: .58,
      wind: '安',
      title: '安全边界',
      subtitle: '隐私、情绪和安全问题，必须找现实中的大人',
      tiles: ['隐', '私', '停', '告'],
      bullets: ['不上传姓名住址', '不上传照片密码', '不舒服就停止'],
    },
    {
      at: .73,
      wind: '核',
      title: '三步核查',
      subtitle: '先问 AI，后查来源，再用自己的话讲出来',
      tiles: ['问', '查', '讲', '会'],
      bullets: ['说不清就没学会', '来源比语气更重要', '最后由人负责'],
    },
    {
      at: .86,
      wind: '和',
      title: '家庭小实验',
      subtitle: '找生活里的 AI，拆开看它如何做判断',
      tiles: ['看', '问', '验', '想'],
      bullets: ['推荐视频', '拍照识别', '语音助手'],
    },
  ];

  function activeSlide(progress) {
    let current = slides[0];
    for (const slide of slides) {
      if (progress >= slide.at) current = slide;
    }
    return current;
  }

  function drawTile(text, x, y, w, h, color = '#147a56') {
    ctx.save();
    ctx.fillStyle = '#d9c9a8';
    roundRect(x + 4, y + 7, w, h, 9);
    ctx.fill();
    ctx.fillStyle = '#fff8e8';
    ctx.strokeStyle = '#bda981';
    ctx.lineWidth = 2;
    roundRect(x, y, w, h, 9);
    ctx.fill();
    ctx.stroke();
    ctx.fillStyle = color;
    ctx.font = `900 ${Math.floor(h * .43)}px "PingFang SC", sans-serif`;
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.fillText(text, x + w / 2, y + h / 2 + 1);
    ctx.restore();
  }

  function roundRect(x, y, w, h, r) {
    ctx.beginPath();
    ctx.moveTo(x + r, y);
    ctx.arcTo(x + w, y, x + w, y + h, r);
    ctx.arcTo(x + w, y + h, x, y + h, r);
    ctx.arcTo(x, y + h, x, y, r);
    ctx.arcTo(x, y, x + w, y, r);
    ctx.closePath();
  }

  function wrapText(text, x, y, maxWidth, lineHeight, font, color) {
    ctx.font = font;
    ctx.fillStyle = color;
    ctx.textAlign = 'left';
    ctx.textBaseline = 'top';
    const words = Array.from(text);
    let line = '';
    const lines = [];
    for (const word of words) {
      const next = line + word;
      if (ctx.measureText(next).width > maxWidth && line) {
        lines.push(line);
        line = word;
      } else {
        line = next;
      }
    }
    if (line) lines.push(line);
    lines.forEach((item, index) => ctx.fillText(item, x, y + index * lineHeight));
    return lines.length * lineHeight;
  }

  function draw(slide, elapsed, duration) {
    ctx.clearRect(0, 0, width, height);
    ctx.fillStyle = '#0a3f32';
    ctx.fillRect(0, 0, width, height);
    ctx.fillStyle = 'rgba(255,255,255,.06)';
    for (let y = 0; y < height; y += 28) {
      for (let x = 0; x < width; x += 28) {
        ctx.fillRect(x, y, 1, 1);
      }
    }

    ctx.fillStyle = '#6d3f22';
    ctx.fillRect(0, 0, width, 32);
    ctx.fillRect(0, height - 32, width, 32);
    ctx.fillRect(0, 0, 32, height);
    ctx.fillRect(width - 32, 0, 32, height);

    drawTile(slide.wind, 82, 78, 104, 138, slide.wind === '安' || slide.wind === '中' ? '#b12e25' : '#c79232');

    slide.tiles.forEach((tile, index) => {
      drawTile(tile, 244 + index * 88, 82, 70, 94, index === 0 || tile === 'AI' ? '#b12e25' : '#147a56');
    });

    ctx.fillStyle = '#fff8e8';
    ctx.strokeStyle = '#bda981';
    ctx.lineWidth = 2;
    roundRect(244, 218, 860, 124, 10);
    ctx.fill();
    ctx.stroke();
    ctx.fillStyle = '#221d18';
    ctx.font = '900 54px "PingFang SC", sans-serif';
    ctx.textAlign = 'left';
    ctx.textBaseline = 'top';
    wrapText(slide.title, 274, 244, 800, 60, '900 54px "PingFang SC", sans-serif', '#221d18');

    wrapText(slide.subtitle, 252, 384, 850, 42, '800 32px "PingFang SC", sans-serif', '#fff4d8');

    slide.bullets.forEach((bullet, index) => {
      const y = 486 + index * 58;
      drawTile(String(index + 1), 258, y - 8, 42, 56, '#147a56');
      wrapText(bullet, 322, y, 720, 36, '700 28px "PingFang SC", sans-serif', '#fff9e8');
    });

    const progress = Math.min(1, elapsed / duration);
    ctx.fillStyle = '#fff8e8';
    roundRect(82, 650, 1116, 16, 8);
    ctx.fill();
    ctx.fillStyle = '#c79232';
    roundRect(82, 650, 1116 * progress, 16, 8);
    ctx.fill();
  }

  let animationId = 0;
  const stopped = new Promise((resolveStopped) => {
    recorder.onstop = resolveStopped;
  });

  recorder.start(1000);
  await audioContext.resume();
  source.start(0);
  console.log('录制已开始');

  const duration = renderSeconds || wavDuration || audioBuffer.duration || 70;
  const start = performance.now();

  await new Promise((resolveEnd) => {
    setTimeout(() => {
      console.log('到达录制时长，准备停止');
      resolveEnd();
    }, (duration + .5) * 1000);
    function frame() {
      const elapsed = (performance.now() - start) / 1000;
      const progress = Math.min(1, elapsed / duration);
      draw(activeSlide(progress), elapsed, duration);
      animationId = requestAnimationFrame(frame);
    }
    frame();
  });

  cancelAnimationFrame(animationId);
  draw(slides[slides.length - 1], duration, duration);
  await new Promise((resolveDelay) => setTimeout(resolveDelay, 500));
  console.log('调用 recorder.stop');
  recorder.stop();
  await stopped;
  console.log(`录制块数量：${chunks.length}`);

  const blob = new Blob(chunks, { type: preferredMime });
  console.log(`Blob 大小：${blob.size}`);
  const buffer = await blob.arrayBuffer();
  return {
    mimeType: preferredMime,
    bytes: Array.from(new Uint8Array(buffer)),
  };
}, { wavDataUrl, wavDuration, renderSeconds });

const outputPath = videoResult.mimeType.startsWith('video/mp4') ? MP4_PATH : WEBM_PATH;
await writeFile(outputPath, Buffer.from(videoResult.bytes));
await browser.close();

console.log(`已生成：${outputPath}`);
