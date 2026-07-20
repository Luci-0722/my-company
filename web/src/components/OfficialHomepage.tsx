import { useEffect, useRef, type CSSProperties } from 'react';

const githubRepositoryUrl = 'https://github.com/Luci-0722/my-company';
const latestReleaseUrl = `${githubRepositoryUrl}/releases/latest`;

const featureSections = [
  {
    title: '创建项目公司',
    text: '把一个真实项目变成公司里的项目组。需求、代码、文件变更、终端输出和员工聊天会在同一张工作图里沉淀。',
    image: '/assets/official-home/opc-office.png',
    alt: 'nocode 项目公司办公室截图',
  },
  {
    title: '团队协作',
    text: 'main、explorer、plan、verification、general-purpose 等员工可以群聊、私聊、互相交接上下文，再回到文件和终端里执行。',
    image: '/assets/official-home/opc-chat.png',
    alt: 'nocode 团队聊天截图',
  },
  {
    title: '真实工作流',
    text: '员工不是只会说话。文件修改、命令输出、计划、验证和复盘都会集中展示，老板可以像验收项目一样验收 Agent 工作。',
    image: '/assets/official-home/opc-changes.png',
    alt: 'nocode 文件变更截图',
  },
];

const flowItems = ['项目创建', '团队招聘', '群聊协作', '私聊传话', '技能采购', '文件修改', '终端执行', '复盘验收', '办公室游戏'];

const capabilityItems = [
  {
    title: '会做项目',
    text: '从需求拆解到代码变更、测试验证和项目文件浏览，员工围绕同一个工作区推进，不是散开的聊天窗口。',
    image: '/assets/official-home/opc-overview.png',
    alt: '项目概览截图',
  },
  {
    title: '会玩狼人杀',
    text: '谁是卧底、狼人杀、剧本杀、投票淘汰都可以在办公室群聊里跑。公开发言走群聊，身份和线索走私聊。',
    image: '/assets/official-home/opc-chat.png',
    alt: '办公室群聊截图',
  },
  {
    title: '会和助理心灵沟通',
    text: '董事长助理负责提醒、整理状态、向项目负责人传话。你不需要每个项目都翻一遍，助理会把公司状态带回来。',
    image: '/assets/official-home/boss-desktop-concept.png',
    alt: '董事长助理桌面截图',
  },
  {
    title: '会公司级合作',
    text: '公司通讯让董事长办公室和项目团队互相传递消息。跨项目的上下文先归档，再按工号投递给合适员工。',
    image: '/assets/official-home/opc-office.png',
    alt: '公司中枢截图',
  },
];

const systemModules = [
  {
    title: '上下文治理',
    text: '长会话会自动裁剪旧工具结果并生成临时摘要，在上下文窗口内保留近期任务、关键结论和正在执行的工作。',
    terms: ['工具结果裁剪', '临时摘要', '近期轮次', '上下文压缩'],
  },
  {
    title: '技能市场',
    text: '从市场采购 Agent Skill 到公司或项目，也可以导入本地 zip。公司级技能给所有项目使用，项目级技能只服务当前仓库。',
    terms: ['ClawHub', '公司采购', '项目采购', '本地导入'],
  },
  {
    title: '员工自定义',
    text: '员工岗位、模型、工具箱、外观形象和协作协议都能配置。每个员工可以有不同能力边界和不同工作风格。',
    terms: ['岗位配置', '模型选择', '工具权限', '形象整容'],
  },
  {
    title: '外部协作',
    text: '公司可以连接外部渠道，把指定项目、会话和员工绑定起来。远程消息进入办公室后仍然按团队规则协作。',
    terms: ['渠道绑定', '团队负责人', '公司消息', '异步收件箱'],
  },
];

const spriteRoster = [
  { name: '董事长', image: '/assets/office-sprites/characters/chairman-01/standing/character-chairman-01-standing.png' },
  { name: '助理', image: '/assets/office-sprites/characters/assistant-01/standing/character-assistant-01-standing.png' },
  { name: '产品', image: '/assets/office-sprites/characters/style-02/standing/character-style-02-standing.png' },
  { name: '开发', image: '/assets/office-sprites/characters/style-04/standing/character-style-04-standing.png' },
  { name: '验证', image: '/assets/office-sprites/characters/style-06/standing/character-style-06-standing.png' },
  { name: '探索', image: '/assets/office-sprites/characters/style-08/standing/character-style-08-standing.png' },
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
        <a className="official-brand" href="#/my-company" aria-label="My Company 首页">
          <img src="/assets/brand/my-company-logo.png" alt="" />
          <strong>My Company</strong>
        </a>
        <div>
          <a href="#company-core">公司中枢</a>
          <a href="#team-flow">项目团队</a>
          <a href="#capabilities">功能全景</a>
          <a href="#systems">系统能力</a>
          <a className="official-nav-action" href={latestReleaseUrl}>下载</a>
        </div>
      </nav>

      <section className="official-hero">
        <div className="official-hero-copy">
          <h1>把 AI 员工带进你的公司</h1>
          <p>创建董事长办公室、组建项目团队，让 Agent 在真实工作区里沟通、执行、复盘。</p>
          <div className="official-hero-actions">
            <a href={latestReleaseUrl}>下载最新版</a>
            <a href="#capabilities">查看能力</a>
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

      <section className="official-capabilities" id="capabilities">
        <div className="official-section-head">
          <h2>不是一个聊天壳，是一家公司</h2>
          <p>项目工作、团队协作、娱乐局、公司通讯和桌面助理是同一套运行时里的不同入口。</p>
        </div>
        <div className="official-capability-grid">
          {capabilityItems.map((item, index) => (
            <article className="official-capability" key={item.title}>
              <div>
                <h3>{item.title}</h3>
                <p>{item.text}</p>
              </div>
              <img src={item.image} alt={item.alt} />
              <span>{String(index + 1).padStart(2, '0')}</span>
            </article>
          ))}
        </div>
      </section>

      <section className="official-roster" aria-label="员工自定义展示">
        <div>
          <h2>员工能招聘，也能养成</h2>
          <p>每个员工都有工号、岗位、团队、模型、工具箱和独立外观。团队不是临时变量，而是会留在公司档案里的组织。</p>
        </div>
        <div className="official-roster-line">
          {spriteRoster.map((item, index) => (
            <figure style={{ '--delay': `${index * 0.16}s` } as CSSProperties} key={item.name}>
              <img src={item.image} alt={`${item.name}像素角色`} />
              <figcaption>{item.name}</figcaption>
            </figure>
          ))}
        </div>
      </section>

      <section className="official-modules" id="systems">
        <div className="official-section-head">
          <h2>把能力装进公司制度里</h2>
          <p>记忆、技能、员工和外部渠道不是散落配置，而是围绕公司和项目两级权限组织起来。</p>
        </div>
        <div className="official-module-list">
          {systemModules.map((module) => (
            <article className="official-module" key={module.title}>
              <h3>{module.title}</h3>
              <p>{module.text}</p>
              <div>
                {module.terms.map((term) => <span key={term}>{term}</span>)}
              </div>
            </article>
          ))}
        </div>
      </section>

      <section className="official-gameplay">
        <img src="/assets/official-home/opc-chat.png" alt="办公室游戏群聊截图" />
        <div>
          <h2>下班能开局，上班能交付</h2>
          <p>狼人杀和谁是卧底用同一套群聊、私聊和投票机制跑起来。游戏结束后，项目团队仍然可以回到需求、代码、验证和复盘。</p>
          <div className="official-gameplay-tags">
            <span>身份私发</span>
            <span>公开发言</span>
            <span>投票淘汰</span>
            <span>复盘记录</span>
          </div>
        </div>
      </section>

      <section className="official-fluid-section" id="fluid-system">
        <div className="official-fluid-copy">
          <h2>非线性协作，让上下文自己找路</h2>
          <p>任务会在公司上下文、项目语境、技能市场和员工能力之间重新分配。流体动画不是背景效果，而是 My Company 的工作方式：信息不断汇合，行动按阻力最小的路径发生。</p>
          <a href={latestReleaseUrl}>开始组建公司</a>
        </div>
        <img src="/assets/official-home/boss-desktop-concept.png" alt="nocode 桌面助理概念截图" />
        <div className="official-fluid-stack" aria-hidden="true">
          <span />
          <span />
          <span />
        </div>
      </section>

      <footer className="official-footer">
        <strong>My Company</strong>
        <span>本地优先的多 Agent Runtime，也是一间能真正干活的像素办公室。</span>
        <div>
          <a className="official-footer-secondary" href={githubRepositoryUrl}>GitHub</a>
          <a href={latestReleaseUrl}>下载最新版</a>
        </div>
      </footer>
    </main>
  );
}
