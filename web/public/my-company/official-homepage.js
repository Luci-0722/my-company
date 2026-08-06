(function () {
  const canvas = document.querySelector('.official-fluid-canvas');
  if (!canvas) return;
  const context = canvas.getContext('2d');
  if (!context) return;

  const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  let frameId = 0;
  let width = 0;
  let height = 0;
  let pointerX = 0.62;
  let pointerY = 0.44;

  const particles = Array.from({ length: 78 }, (_, index) => ({
    offset: index / 78,
    lane: index % 6,
    speed: 0.0018 + (index % 9) * 0.00016,
    size: 1.4 + (index % 5) * 0.55,
  }));

  function resize() {
    const rect = canvas.getBoundingClientRect();
    const ratio = Math.min(window.devicePixelRatio || 1, 2);
    width = Math.max(1, Math.floor(rect.width));
    height = Math.max(1, Math.floor(rect.height));
    canvas.width = Math.floor(width * ratio);
    canvas.height = Math.floor(height * ratio);
    context.setTransform(ratio, 0, 0, ratio, 0, 0);
  }

  function drawCurve(time, lane, alpha) {
    const yBase = height * (0.22 + lane * 0.105);
    const drift = Math.sin(time * 0.00072 + lane * 1.7) * height * 0.035;
    context.beginPath();
    context.moveTo(width * 0.06, yBase + drift);
    context.bezierCurveTo(
      width * (0.19 + pointerX * 0.09),
      height * (0.08 + pointerY * 0.28) + lane * 9,
      width * (0.62 - pointerY * 0.14),
      height * (0.88 - pointerX * 0.22) - lane * 7,
      width * 0.94,
      yBase - drift * 0.7,
    );
    context.strokeStyle = `rgba(57, 88, 65, ${alpha})`;
    context.lineWidth = 1.2 + lane * 0.18;
    context.stroke();
  }

  function pointOnCurve(t, lane, time) {
    const yBase = height * (0.22 + lane * 0.105);
    const drift = Math.sin(time * 0.00072 + lane * 1.7) * height * 0.035;
    const p0 = { x: width * 0.06, y: yBase + drift };
    const p1 = { x: width * (0.19 + pointerX * 0.09), y: height * (0.08 + pointerY * 0.28) + lane * 9 };
    const p2 = { x: width * (0.62 - pointerY * 0.14), y: height * (0.88 - pointerX * 0.22) - lane * 7 };
    const p3 = { x: width * 0.94, y: yBase - drift * 0.7 };
    const mt = 1 - t;
    return {
      x: mt ** 3 * p0.x + 3 * mt ** 2 * t * p1.x + 3 * mt * t ** 2 * p2.x + t ** 3 * p3.x,
      y: mt ** 3 * p0.y + 3 * mt ** 2 * t * p1.y + 3 * mt * t ** 2 * p2.y + t ** 3 * p3.y,
    };
  }

  function draw(time) {
    context.clearRect(0, 0, width, height);
    const background = context.createLinearGradient(0, 0, width, height);
    background.addColorStop(0, '#efe2c7');
    background.addColorStop(0.48, '#d7c09a');
    background.addColorStop(1, '#f5ead1');
    context.fillStyle = background;
    context.fillRect(0, 0, width, height);

    context.globalCompositeOperation = 'multiply';
    for (let lane = 0; lane < 6; lane += 1) {
      drawCurve(time, lane, 0.14 + lane * 0.014);
    }

    context.globalCompositeOperation = 'source-over';
    particles.forEach((particle) => {
      const t = reduceMotion ? particle.offset : (particle.offset + time * particle.speed) % 1;
      const wave = Math.sin(t * Math.PI * 2 + particle.lane) * 10;
      const point = pointOnCurve(t, particle.lane, time);
      context.beginPath();
      context.fillStyle = particle.lane % 2 === 0 ? 'rgba(36, 49, 39, 0.78)' : 'rgba(189, 128, 39, 0.74)';
      context.arc(point.x, point.y + wave, particle.size, 0, Math.PI * 2);
      context.fill();
    });

    context.fillStyle = 'rgba(29, 35, 31, 0.9)';
    context.fillRect(width * 0.43, height * 0.38, width * 0.14, 2);
    context.fillRect(width * 0.49, height * 0.26, 2, height * 0.27);
    context.fillStyle = 'rgba(245, 233, 205, 0.9)';
    context.fillRect(width * 0.455, height * 0.305, width * 0.09, height * 0.08);

    if (!reduceMotion) {
      frameId = requestAnimationFrame(draw);
    }
  }

  canvas.addEventListener('pointermove', (event) => {
    const rect = canvas.getBoundingClientRect();
    pointerX = Math.min(Math.max((event.clientX - rect.left) / rect.width, 0), 1);
    pointerY = Math.min(Math.max((event.clientY - rect.top) / rect.height, 0), 1);
  });

  window.addEventListener('resize', () => {
    resize();
    if (reduceMotion) draw(0);
  });

  resize();
  draw(0);
  if (!reduceMotion) frameId = requestAnimationFrame(draw);
  window.addEventListener('pagehide', () => cancelAnimationFrame(frameId));
}());

(function () {
  const countElement = document.querySelector('[data-download-count]');
  const downloadLinks = document.querySelectorAll('[data-download-platform][data-download-version]');
  if (!countElement || downloadLinks.length === 0) return;

  function renderCount(total) {
    countElement.innerHTML = '<span aria-hidden="true">↘</span> 已累计下载 <strong>'
      + total.toLocaleString('zh-CN')
      + '</strong> 次';
    countElement.hidden = false;
  }

  fetch('/api/downloads')
    .then((response) => response.ok ? response.json() : Promise.reject(new Error('下载统计不可用')))
    .then((payload) => {
      if (typeof payload.data?.total === 'number' && payload.data.total >= 0) {
        renderCount(payload.data.total);
      }
    })
    .catch(() => undefined);

  downloadLinks.forEach((link) => {
    link.addEventListener('click', () => {
      fetch('/api/downloads', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          platform: link.dataset.downloadPlatform,
          version: link.dataset.downloadVersion,
        }),
        keepalive: true,
      })
        .then((response) => response.ok ? response.json() : Promise.reject(new Error('下载统计不可用')))
        .then((payload) => {
          if (typeof payload.data?.total === 'number' && payload.data.total >= 0) {
            renderCount(payload.data.total);
          }
        })
        .catch(() => undefined);
    });
  });
}());
