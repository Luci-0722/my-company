import { useEffect, useRef, type CSSProperties } from 'react';

const featureSections = [
  {
    title: '公司中枢',
    text: '董事长办公室负责公司级记忆、模型策略和跨项目沟通。助理先整理上下文，再把任务送到合适团队。',
    image: '/assets/official-home/opc-office.png',
    alt: 'nocode 董事长办公室截图',
  },
  {
    title: '项目团队',
    text: '每个项目都有自己的员工、群聊、终端、文件和变更记录。你看到的是工作现场，不是一串孤立对话。',
    image: '/assets/official-home/opc-chat.png',
    alt: 'nocode 团队聊天截图',
  },
  {
    title: '流体协作',
    text: '任务不是线性排队，而是在公司、项目组和个人员工之间流动。消息、审批和复盘会沿着上下文自动汇合。',
    image: '/assets/official-home/opc-changes.png',
    alt: 'nocode 文件变更截图',
  },
];

const flowItems = [
  '公司记忆',
  '项目群聊',
  '工具审批',
  '文件修改',
  '终端执行',
  '自我复盘',
];

function FluidCanvas() {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return undefined;
    const context = canvas.getContext('2d');
    if (!context) return undefined;
    const targetCanvas = canvas;
    const drawingContext = context;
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
      const rect = targetCanvas.getBoundingClientRect();
      const ratio = Math.min(window.devicePixelRatio || 1, 2);
      width = Math.max(1, Math.floor(rect.width));
      height = Math.max(1, Math.floor(rect.height));
      targetCanvas.width = Math.floor(width * ratio);
      targetCanvas.height = Math.floor(height * ratio);
      drawingContext.setTransform(ratio, 0, 0, ratio, 0, 0);
    }

    function drawCurve(time: number, lane: number, alpha: number) {
      const yBase = height * (0.22 + lane * 0.105);
      const drift = Math.sin(time * 0.00072 + lane * 1.7) * height * 0.035;
      drawingContext.beginPath();
      drawingContext.moveTo(width * 0.06, yBase + drift);
      drawingContext.bezierCurveTo(
        width * (0.19 + pointerX * 0.09),
        height * (0.08 + pointerY * 0.28) + lane * 9,
        width * (0.62 - pointerY * 0.14),
        height * (0.88 - pointerX * 0.22) - lane * 7,
        width * 0.94,
        yBase - drift * 0.7,
      );
      drawingContext.strokeStyle = `rgba(57, 88, 65, ${alpha})`;
      drawingContext.lineWidth = 1.2 + lane * 0.18;
      drawingContext.stroke();
    }

    function pointOnCurve(t: number, lane: number, time: number) {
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

    function draw(time: number) {
      drawingContext.clearRect(0, 0, width, height);
      const background = drawingContext.createLinearGradient(0, 0, width, height);
      background.addColorStop(0, '#efe2c7');
      background.addColorStop(0.48, '#d7c09a');
      background.addColorStop(1, '#f5ead1');
      drawingContext.fillStyle = background;
      drawingContext.fillRect(0, 0, width, height);

      drawingContext.globalCompositeOperation = 'multiply';
      for (let lane = 0; lane < 6; lane += 1) {
        drawCurve(time, lane, 0.14 + lane * 0.014);
      }

      drawingContext.globalCompositeOperation = 'source-over';
      particles.forEach((particle) => {
        const t = reduceMotion ? particle.offset : (particle.offset + time * particle.speed) % 1;
        const wave = Math.sin(t * Math.PI * 2 + particle.lane) * 10;
        const point = pointOnCurve(t, particle.lane, time);
        drawingContext.beginPath();
        drawingContext.fillStyle = particle.lane % 2 === 0 ? 'rgba(36, 49, 39, 0.78)' : 'rgba(189, 128, 39, 0.74)';
        drawingContext.arc(point.x, point.y + wave, particle.size, 0, Math.PI * 2);
        drawingContext.fill();
      });

      drawingContext.fillStyle = 'rgba(29, 35, 31, 0.9)';
      drawingContext.fillRect(width * 0.43, height * 0.38, width * 0.14, 2);
      drawingContext.fillRect(width * 0.49, height * 0.26, 2, height * 0.27);
      drawingContext.fillStyle = 'rgba(245, 233, 205, 0.9)';
      drawingContext.fillRect(width * 0.455, height * 0.305, width * 0.09, height * 0.08);

      if (!reduceMotion) {
        frameId = requestAnimationFrame(draw);
      }
    }

    function handlePointerMove(event: PointerEvent) {
      const rect = targetCanvas.getBoundingClientRect();
      pointerX = Math.min(Math.max((event.clientX - rect.left) / rect.width, 0), 1);
      pointerY = Math.min(Math.max((event.clientY - rect.top) / rect.height, 0), 1);
    }

    resize();
    draw(0);
    window.addEventListener('resize', resize);
    targetCanvas.addEventListener('pointermove', handlePointerMove);
    if (!reduceMotion) frameId = requestAnimationFrame(draw);
    return () => {
      cancelAnimationFrame(frameId);
      window.removeEventListener('resize', resize);
      targetCanvas.removeEventListener('pointermove', handlePointerMove);
    };
  }, []);

  return <canvas ref={canvasRef} className="official-fluid-canvas" aria-label="非线性任务流体动画" />;
}

export function OfficialHomepage() {
  return (
    <main className="official-homepage">
      <nav className="official-nav" aria-label="官方主页导航">
        <a className="official-brand" href="#/my-company" aria-label="nocode my company 首页">
          <span>n</span>
          <strong>nocode my company</strong>
        </a>
        <div>
          <a href="#company-core">公司中枢</a>
          <a href="#team-flow">项目团队</a>
          <a href="#fluid-system">流体协作</a>
          <a className="official-nav-action" href="#/">进入应用</a>
        </div>
      </nav>

      <section className="official-hero">
        <div className="official-hero-copy">
          <h1>把 AI 员工带进你的公司</h1>
          <p>创建董事长办公室、组建项目团队，让 Agent 在真实工作区里沟通、执行、复盘。</p>
          <div className="official-hero-actions">
            <a href="#/">进入公司</a>
            <a href="#fluid-system">查看机制</a>
          </div>
        </div>
        <div className="official-hero-stage" aria-label="nocode 公司工作流动画">
          <FluidCanvas />
          <img className="official-hero-shot" src="/assets/official-home/opc-office.png" alt="nocode 像素办公室游戏内截图" />
          <img className="official-boss" src="/assets/office-sprites/characters/chairman-01/standing/character-chairman-01-standing.png" alt="像素风董事长角色" />
          <img className="official-assistant" src="/assets/office-sprites/characters/assistant-01/standing/character-assistant-01-standing.png" alt="像素风董事长助理角色" />
          <div className="official-orbit-label first">需求</div>
          <div className="official-orbit-label second">执行</div>
          <div className="official-orbit-label third">复盘</div>
        </div>
      </section>

      <section className="official-flow-strip" aria-label="工作流节点">
        {flowItems.map((item, index) => (
          <span style={{ '--delay': `${index * 0.12}s` } as CSSProperties} key={item}>{item}</span>
        ))}
      </section>

      <section className="official-feature-grid" id="company-core">
        {featureSections.map((section) => (
          <article className="official-feature" key={section.title}>
            <img src={section.image} alt={section.alt} />
            <div>
              <h2>{section.title}</h2>
              <p>{section.text}</p>
            </div>
          </article>
        ))}
      </section>

      <section className="official-system" id="team-flow">
        <div>
          <h2>办公室不是装饰，是操作系统</h2>
          <p>聊天、文件、终端、审批和员工状态在同一张工作图里移动。你可以从动画办公室进入，也可以切到控制台查看每一次真实执行。</p>
        </div>
        <img src="/assets/official-home/opc-overview.png" alt="nocode 控制台概览截图" />
        <div className="official-system-board" aria-label="公司运行机制">
          <span>董事长办公室</span>
          <span>公司通讯</span>
          <span>项目群聊</span>
          <span>员工执行</span>
          <span>文件变更</span>
          <span>终端输出</span>
        </div>
      </section>

      <section className="official-fluid-section" id="fluid-system">
        <div className="official-fluid-copy">
          <h2>非线性协作，让上下文自己找路</h2>
          <p>任务会在公司记忆、项目语境和员工能力之间重新分配。流体动画不是背景效果，而是 nocode my company 的工作方式：信息不断汇合，行动按阻力最小的路径发生。</p>
          <a href="#/">开始组建公司</a>
        </div>
        <img src="/assets/official-home/boss-desktop-concept.png" alt="nocode 桌面助理概念截图" />
        <div className="official-fluid-stack" aria-hidden="true">
          <span />
          <span />
          <span />
        </div>
      </section>
    </main>
  );
}
