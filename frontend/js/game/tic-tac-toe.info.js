// Information about Tic-Tac-Toe, shown in the main content of index.html when
// the game is selected in the sidebar. js/games.js injects this string into
// <main id="mainContent">.

export const info = `
<article class="info info-game">
  <div class="info-inner">

    <header class="info-hero">
      <div class="info-hero-text">
        <h1 class="info-title">Tic-Tac-Toe</h1>
        <p class="info-lead">Take turns placing your mark on a 3×3 board. The first player to get three in a row wins.</p>
        <dl class="info-meta">
          <div><dt>Players</dt><dd>2</dd></div>
          <div><dt>Board</dt><dd>3 × 3</dd></div>
          <div data-if="turnSeconds"><dt>Move clock</dt><dd><span data-fill="turnSeconds"></span> s per move</dd></div>
        </dl>
      </div>

      <figure class="info-figure info-figure--board">
        <div class="info-board info-board--ttt" role="img" aria-label="A finished Tic-Tac-Toe board. X has three in a row on the diagonal.">
          <span class="info-cell info-cell--mark info-cell--win">X</span><span class="info-cell info-cell--mark">O</span><span class="info-cell info-cell--mark"></span>
          <span class="info-cell info-cell--mark"></span><span class="info-cell info-cell--mark info-cell--win">X</span><span class="info-cell info-cell--mark">O</span>
          <span class="info-cell info-cell--mark"></span><span class="info-cell info-cell--mark"></span><span class="info-cell info-cell--mark info-cell--win">X</span>
        </div>
        <figcaption>X wins with three in a row on the diagonal.</figcaption>
      </figure>
    </header>

    <section class="info-section">
      <h2 class="info-heading">How to play</h2>
      <ol class="info-steps info-steps--3">
        <li><strong>X moves first</strong><span>One player is X and the other is O. The game tells you which one you are.</span></li>
        <li><strong>Take turns</strong><span>On your turn, click an empty cell to place your mark.</span></li>
        <li><strong>Three in a row</strong><span>Line up three of your marks across, down or diagonally to win.</span></li>
      </ol>
    </section>

    <div class="info-grid">
      <section class="info-section">
        <h2 class="info-heading">Good to know</h2>
        <ul class="info-rules">
          <li>If the board fills up and nobody has three in a row, the game is a draw.</li>
          <li data-if="turnSeconds">You have <span data-fill="turnSeconds"></span> seconds for each move. If the clock runs out on your turn, you lose the game.</li>
          <li>If your opponent disconnects, the game ends.</li>
        </ul>
      </section>

      <section class="info-section">
        <h2 class="info-heading">Your rating</h2>
        <ul class="info-rules">
          <li>Tic-Tac-Toe has its own rating. It starts at 500 and changes after every match.</li>
          <li>A draw counts as half a win, so a draw against a higher-rated player can still raise your rating.</li>
        </ul>
      </section>
    </div>

  </div>
</article>
`;
