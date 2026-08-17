/* ===== 21 点 Blackjack - 游戏逻辑 ===== */
(function () {
  'use strict';

  // ---------- 1. 牌堆与抽牌 ----------
  const SUITS = ['♠', '♥', '♦', '♣'];
  const RANKS = ['A', '2', '3', '4', '5', '6', '7', '8', '9', '10', 'J', 'Q', 'K'];

  function buildDeck() {
    const deck = [];
    for (const suit of SUITS) {
      for (const rank of RANKS) {
        deck.push({ rank, suit, value: cardValue(rank) });
      }
    }
    return deck;
  }

  function cardValue(rank) {
    if (rank === 'A') return 11; // A 特殊处理
    if (rank === 'K' || rank === 'Q' || rank === 'J') return 10;
    return parseInt(rank, 10);
  }

  function shuffle(deck) {
    for (let i = deck.length - 1; i > 0; i--) {
      const j = Math.floor(Math.random() * (i + 1));
      [deck[i], deck[j]] = [deck[j], deck[i]];
    }
    return deck;
  }

  function createDeck() {
    return shuffle(buildDeck());
  }

  // ---------- 2. 点数计算（软点数：A=1/11 取最优） ----------
  function handValue(hand) {
    let total = 0;
    let aces = 0;
    for (const card of hand) {
      total += card.value;
      if (card.rank === 'A') aces++;
    }
    // 把 A 从 11 降为 1（每降一个 -10），直到 ≤21 或 A 用完
    while (total > 21 && aces > 0) {
      total -= 10;
      aces--;
    }
    return total;
  }

  function isBlackjack(hand) {
    return hand.length === 2 && handValue(hand) === 21;
  }

  function isBust(hand) {
    return handValue(hand) > 21;
  }

  // ---------- 3. 状态机 ----------
  const GameState = {
    IDLE: 'idle',
    PLAYER_TURN: 'player_turn',
    DEALER_TURN: 'dealer_turn',
    ROUND_END: 'round_end',
  };

  const game = {
    deck: [],
    player: [],
    dealer: [],
    state: GameState.IDLE,
    score: { win: 0, lose: 0, push: 0 },
    dealerTimer: null,
    resultLock: false, // 防止结算期间重复触发
  };

  // ---------- DOM 引用 ----------
  const dealerCardsEl = document.getElementById('dealer-cards');
  const dealerPointsEl = document.getElementById('dealer-points');
  const playerCardsEl = document.getElementById('player-cards');
  const playerPointsEl = document.getElementById('player-points');
  const messageEl = document.getElementById('message');
  const scoreEl = document.getElementById('score');
  const dealBtn = document.getElementById('deal-btn');
  const hitBtn = document.getElementById('hit-btn');
  const standBtn = document.getElementById('stand-btn');

  // ---------- 4. 渲染 ----------
  function renderCard(card, faceDown) {
    const el = document.createElement('div');
    if (faceDown) {
      el.className = 'card face-down';
      return el;
    }
    const isRed = card.suit === '♥' || card.suit === '♦';
    el.className = 'card' + (isRed ? ' red' : '');
    el.innerHTML =
      '<span class="corner">' + card.rank + '<br>' + card.suit + '</span>' +
      '<span class="rank">' + card.rank + '</span>' +
      '<span class="suit-main">' + card.suit + '</span>' +
      '<span class="corner bottom">' + card.rank + '<br>' + card.suit + '</span>';
    return el;
  }

  function renderCards(container, hand, options) {
    options = options || {};
    container.innerHTML = '';
    hand.forEach(function (card, index) {
      const faceDown = options.hiddenFirst && index === 1;
      container.appendChild(renderCard(card, faceDown));
    });
  }

  function updateScoreboard() {
    const s = game.score;
    scoreEl.textContent = '胜 ' + s.win + ' · 负 ' + s.lose + ' · 平 ' + s.push;
  }

  function showMessage(text) {
    messageEl.textContent = text;
    // 重新触发动画
    messageEl.classList.remove('animate-in');
    void messageEl.offsetWidth;
    messageEl.classList.add('animate-in');
  }

  function updateButtons() {
    const state = game.state;
    const inPlayerTurn = state === GameState.PLAYER_TURN;
    const canDeal = state === GameState.IDLE || state === GameState.ROUND_END;
    dealBtn.disabled = !canDeal;
    hitBtn.disabled = !inPlayerTurn;
    standBtn.disabled = !inPlayerTurn;
    dealBtn.textContent = state === GameState.ROUND_END ? '再来一局' : '发牌';
  }

  function updatePoints() {
    // 玩家始终显示完整点数
    playerPointsEl.textContent = handValue(game.player) > 0 ? '你的点数: ' + handValue(game.player) : '';
    // 庄家：隐藏牌未翻开时只显示明牌点数
    if (game.state === GameState.PLAYER_TURN && game.dealer.length >= 2) {
      dealerPointsEl.textContent = '明牌 ' + game.dealer[0].value;
    } else {
      dealerPointsEl.textContent = game.dealer.length > 0 ? '庄家点数: ' + handValue(game.dealer) : '';
    }
  }

  function syncUI() {
    renderCards(dealerCardsEl, game.dealer, { hiddenFirst: game.state === GameState.PLAYER_TURN });
    renderCards(playerCardsEl, game.player, {});
    updatePoints();
    updateButtons();
    updateScoreboard();
  }

  // ---------- 5. 游戏流程 ----------
  function deal() {
    if (game.dealerTimer) {
      clearTimeout(game.dealerTimer);
      game.dealerTimer = null;
    }
    game.resultLock = false;
    game.deck = createDeck();
    game.player = [];
    game.dealer = [];
    // 玩家 2 张，庄家 2 张（第 2 张隐藏）
    game.player.push(draw());
    game.dealer.push(draw());
    game.player.push(draw());
    game.dealer.push(draw());

    game.state = GameState.PLAYER_TURN;
    showMessage('你的回合');
    syncUI();

    // 开局自然 21 点（Blackjack）检查：玩家与庄家同时判断
    const playerBJ = isBlackjack(game.player);
    const dealerBJ = isBlackjack(game.dealer);
    if (playerBJ && dealerBJ) {
      finishRound('push', '双方 Blackjack！平局');
      return;
    }
    if (dealerBJ) {
      // 庄家自然 21 点：玩家立即判负
      finishRound('lose', '庄家 Blackjack！你输了');
      return;
    }
    if (playerBJ) {
      endWithBlackjack();
    }
  }

  function draw() {
    if (game.deck.length === 0) {
      game.deck = createDeck();
    }
    return game.deck.pop();
  }

  function hit() {
    if (game.state !== GameState.PLAYER_TURN || game.resultLock) return;
    game.player.push(draw());
    renderCards(playerCardsEl, game.player, {});
    updatePoints();
    if (isBust(game.player)) {
      finishRound('lose', '💥 爆牌！庄家胜');
      return;
    }
    if (handValue(game.player) === 21) {
      // 非自然 21（多于两张），不强制停，让玩家选择；这里保持玩家回合
    }
  }

  function stand() {
    if (game.state !== GameState.PLAYER_TURN || game.resultLock) return;
    game.state = GameState.DEALER_TURN;
    showMessage('庄家回合…');
    syncUI();
    runDealerTurn();
  }

  function runDealerTurn() {
    // 翻牌：隐藏牌翻开
    game.state = GameState.DEALER_TURN;
    game.dealerTimer = window.setTimeout(function () {
      renderCards(dealerCardsEl, game.dealer, {});
      dealerPointsEl.textContent = '庄家点数: ' + handValue(game.dealer);
      // 庄家 <17 补牌，≥17 停止
      if (handValue(game.dealer) < 17) {
        game.dealer.push(draw());
        renderCards(dealerCardsEl, game.dealer, {});
        dealerPointsEl.textContent = '庄家点数: ' + handValue(game.dealer);
        game.dealerTimer = window.setTimeout(runDealerTurn, 800);
      } else {
        resolveDealerResult();
      }
    }, 800);
  }

  function resolveDealerResult() {
    const dealerTotal = handValue(game.dealer);
    if (isBust(game.dealer)) {
      finishRound('win', '庄家爆牌！你赢了 🎉');
      return;
    }
    const playerTotal = handValue(game.player);
    if (dealerTotal > playerTotal) {
      finishRound('lose', '庄家胜');
    } else if (dealerTotal < playerTotal) {
      finishRound('win', '你赢了 🎉');
    } else {
      finishRound('push', '平局');
    }
  }

  function endWithBlackjack() {
    game.resultLock = true;
    game.state = GameState.ROUND_END;
    // 庄家若有 Blackjack 则平局，否则玩家 Blackjack 胜
    if (isBlackjack(game.dealer)) {
      finishRound('push', '双方 Blackjack！平局');
    } else {
      finishRound('win', 'Blackjack！🎉', true);
    }
  }

  function finishRound(result, message, isBlackjackWin) {
    if (game.dealerTimer) {
      clearTimeout(game.dealerTimer);
      game.dealerTimer = null;
    }
    game.resultLock = true;
    game.state = GameState.ROUND_END;
    if (result === 'win') game.score.win += isBlackjackWin ? 2 : 1;
    else if (result === 'lose') game.score.lose += 1;
    else game.score.push += 1;
    showMessage(message);
    syncUI();
  }

  // ---------- 事件绑定 ----------
  dealBtn.addEventListener('click', deal);
  hitBtn.addEventListener('click', hit);
  standBtn.addEventListener('click', stand);

  // 初始化
  syncUI();
  updateScoreboard();
})();
