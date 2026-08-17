/* ===== 扫雷 Minesweeper - 游戏逻辑 ===== */
(function () {
  'use strict';

  // ---------- 1. 难度配置 ----------
  const DIFFICULTIES = {
    beginner: { rows: 9, cols: 9, mines: 10 },
    intermediate: { rows: 16, cols: 16, mines: 40 },
  };

  // ---------- 2. 游戏状态 ----------
  const game = {
    rows: 9,
    cols: 9,
    mineCount: 10,
    board: [],       // 二维数组 { mine, revealed, flagged, adjacent }
    started: false,
    gameOver: false,
    won: false,
    elapsed: 0,
    timer: null,
    revealedCount: 0,
  };

  // ---------- DOM 引用 ----------
  const boardEl = document.getElementById('board');
  const mineCounterEl = document.getElementById('mine-counter');
  const timerEl = document.getElementById('timer');
  const faceBtn = document.getElementById('face-btn');
  const bannerEl = document.getElementById('banner');
  const bannerTextEl = document.getElementById('banner-text');
  const restartBtn = document.getElementById('restart-btn');
  const difficultyBtns = document.querySelectorAll('.seg');

  // ---------- 3. 棋盘生成 ----------
  function createBoard(rows, cols, mines) {
    game.rows = rows;
    game.cols = cols;
    game.mineCount = mines;
    game.started = false;
    game.gameOver = false;
    game.won = false;
    game.elapsed = 0;
    game.revealedCount = 0;
    game.board = [];
    for (let r = 0; r < rows; r++) {
      const row = [];
      for (let c = 0; c < cols; c++) {
        row.push({ mine: false, revealed: false, flagged: false, adjacent: 0 });
      }
      game.board.push(row);
    }
    renderBoard();
    updateMineCounter();
    updateTimer();
    faceBtn.textContent = '😀';
    bannerEl.classList.add('hidden');
  }

  function placeMines(safeRow, safeCol) {
    // 首点不踩雷：从候选格中排除首次点击的格子（及可选周边），再随机布雷
    const rows = game.rows;
    const cols = game.cols;
    const candidates = [];
    for (let r = 0; r < rows; r++) {
      for (let c = 0; c < cols; c++) {
        if (r === safeRow && c === safeCol) continue;
        candidates.push({ r, c });
      }
    }
    // Fisher-Yates 洗牌，取前 mineCount 个
    for (let i = candidates.length - 1; i > 0; i--) {
      const j = Math.floor(Math.random() * (i + 1));
      [candidates[i], candidates[j]] = [candidates[j], candidates[i]];
    }
    let placed = 0;
    for (const pos of candidates) {
      if (placed >= game.mineCount) break;
      game.board[pos.r][pos.c].mine = true;
      placed++;
    }
    // 计算相邻雷数
    for (let r = 0; r < rows; r++) {
      for (let c = 0; c < cols; c++) {
        game.board[r][c].adjacent = adjacentMineCount(r, c);
      }
    }
  }

  function adjacentMineCount(r, c) {
    let count = 0;
    for (const [nr, nc] of neighbors(r, c)) {
      if (game.board[nr][nc].mine) count++;
    }
    return count;
  }

  function neighbors(r, c) {
    const result = [];
    for (let dr = -1; dr <= 1; dr++) {
      for (let dc = -1; dc <= 1; dc++) {
        if (dr === 0 && dc === 0) continue;
        const nr = r + dr;
        const nc = c + dc;
        if (nr >= 0 && nr < game.rows && nc >= 0 && nc < game.cols) {
          result.push([nr, nc]);
        }
      }
    }
    return result;
  }

  // ---------- 4. 渲染 ----------
  function renderBoard() {
    boardEl.innerHTML = '';
    boardEl.style.gridTemplateColumns = 'repeat(' + game.cols + ', var(--cell-size))';
    for (let r = 0; r < game.rows; r++) {
      for (let c = 0; c < game.cols; c++) {
        const cell = document.createElement('button');
        cell.className = 'cell';
        cell.dataset.row = String(r);
        cell.dataset.col = String(c);
        boardEl.appendChild(cell);
      }
    }
  }

  function cellEl(r, c) {
    return boardEl.querySelector('[data-row="' + r + '"][data-col="' + c + '"]');
  }

  function refreshCell(r, c) {
    const cell = cellEl(r, c);
    const data = game.board[r][c];
    cell.className = 'cell';
    cell.textContent = '';
    if (!data.revealed) {
      cell.classList.add('hidden');
      if (data.flagged) {
        cell.classList.add('flagged');
        cell.textContent = '🚩';
      }
      return;
    }
    cell.classList.add('revealed');
    if (data.mine) {
      cell.classList.add('mine');
      cell.textContent = '💣';
      return;
    }
    if (data.adjacent > 0) {
      cell.textContent = String(data.adjacent);
      cell.classList.add('num-' + data.adjacent);
    }
  }

  function refreshAll() {
    for (let r = 0; r < game.rows; r++) {
      for (let c = 0; c < game.cols; c++) {
        refreshCell(r, c);
      }
    }
  }

  // ---------- 5. 交互 ----------
  function onLeftClick(r, c) {
    if (game.gameOver) return;
    const data = game.board[r][c];
    if (data.revealed || data.flagged) return;

    if (!game.started) {
      game.started = true;
      placeMines(r, c); // 首点不踩雷
      startTimer();
    }

    if (data.mine) {
      lose(r, c);
      return;
    }

    reveal(r, c);
    checkWin();
  }

  function onRightClick(r, c) {
    if (game.gameOver) return;
    const data = game.board[r][c];
    if (data.revealed) return;
    data.flagged = !data.flagged; // 二态：hidden ↔ flagged
    refreshCell(r, c);
    updateMineCounter();
  }

  function reveal(r, c) {
    const data = game.board[r][c];
    if (data.revealed || data.flagged) return;
    data.revealed = true;
    game.revealedCount++;
    refreshCell(r, c);

    // 0 邻雷 → BFS 区域展开（避免递归栈溢出）
    if (data.adjacent === 0) {
      const queue = [[r, c]];
      const visited = new Set([r + ',' + c]);
      while (queue.length > 0) {
        const [cr, cc] = queue.shift();
        for (const [nr, nc] of neighbors(cr, cc)) {
          const key = nr + ',' + nc;
          if (visited.has(key)) continue;
          visited.add(key);
          const nd = game.board[nr][nc];
          if (nd.revealed || nd.flagged) continue;
          nd.revealed = true;
          game.revealedCount++;
          refreshCell(nr, nc);
          if (nd.adjacent === 0) {
            queue.push([nr, nc]);
          }
        }
      }
    }
  }

  // ---------- 6. 计时 ----------
  function startTimer() {
    if (game.timer) clearInterval(game.timer);
    game.timer = setInterval(function () {
      game.elapsed++;
      updateTimer();
    }, 1000);
  }

  function stopTimer() {
    if (game.timer) {
      clearInterval(game.timer);
      game.timer = null;
    }
  }

  function updateTimer() {
    const m = String(Math.floor(game.elapsed / 60)).padStart(2, '0');
    const s = String(game.elapsed % 60).padStart(2, '0');
    timerEl.textContent = m + ':' + s;
  }

  function updateMineCounter() {
    let flagged = 0;
    for (let r = 0; r < game.rows; r++) {
      for (let c = 0; c < game.cols; c++) {
        if (game.board[r][c].flagged) flagged++;
      }
    }
    const remaining = game.mineCount - flagged;
    mineCounterEl.textContent = '💣 ' + remaining;
  }

  // ---------- 7. 胜负判定 ----------
  function checkWin() {
    const safeCells = game.rows * game.cols - game.mineCount;
    if (game.revealedCount === safeCells) {
      win();
    }
  }

  function win() {
    game.gameOver = true;
    game.won = true;
    stopTimer();
    // 自动给所有地雷插旗
    for (let r = 0; r < game.rows; r++) {
      for (let c = 0; c < game.cols; c++) {
        const data = game.board[r][c];
        if (data.mine && !data.flagged) {
          data.flagged = true;
          refreshCell(r, c);
        }
      }
    }
    updateMineCounter();
    faceBtn.textContent = '😎';
    showBanner('🎉 胜利！用时 ' + timerEl.textContent);
  }

  function lose(boomRow, boomCol) {
    game.gameOver = true;
    stopTimer();
    // 亮出所有地雷
    for (let r = 0; r < game.rows; r++) {
      for (let c = 0; c < game.cols; c++) {
        const data = game.board[r][c];
        if (data.mine) {
          data.revealed = true;
          refreshCell(r, c);
        } else if (data.flagged) {
          // 插错的旗子标红
          const cell = cellEl(r, c);
          cell.classList.add('wrong-flag');
        }
      }
    }
    // 当前引爆的格子高亮
    const boomCell = cellEl(boomRow, boomCol);
    if (boomCell) boomCell.classList.add('boom');
    faceBtn.textContent = '😵';
    showBanner('💥 踩雷了！');
  }

  function showBanner(text) {
    bannerTextEl.textContent = text;
    bannerEl.classList.remove('hidden');
  }

  // ---------- 8. 重开 ----------
  function restart() {
    stopTimer();
    const diff = currentDifficulty();
    createBoard(diff.rows, diff.cols, diff.mines);
  }

  function currentDifficulty() {
    const active = document.querySelector('.seg.active');
    const key = active ? active.dataset.difficulty : 'beginner';
    return DIFFICULTIES[key] || DIFFICULTIES.beginner;
  }

  // ---------- 9. 事件绑定 ----------
  boardEl.addEventListener('click', function (e) {
    const cell = e.target.closest('.cell');
    if (!cell) return;
    const r = parseInt(cell.dataset.row, 10);
    const c = parseInt(cell.dataset.col, 10);
    onLeftClick(r, c);
  });

  boardEl.addEventListener('contextmenu', function (e) {
    e.preventDefault();
    const cell = e.target.closest('.cell');
    if (!cell) return;
    const r = parseInt(cell.dataset.row, 10);
    const c = parseInt(cell.dataset.col, 10);
    onRightClick(r, c);
  });

  faceBtn.addEventListener('click', restart);
  restartBtn.addEventListener('click', restart);

  difficultyBtns.forEach(function (btn) {
    btn.addEventListener('click', function () {
      difficultyBtns.forEach(function (b) { b.classList.remove('active'); });
      btn.classList.add('active');
      restart();
    });
  });

  // ---------- 初始化 ----------
  createBoard(DIFFICULTIES.beginner.rows, DIFFICULTIES.beginner.cols, DIFFICULTIES.beginner.mines);
})();
