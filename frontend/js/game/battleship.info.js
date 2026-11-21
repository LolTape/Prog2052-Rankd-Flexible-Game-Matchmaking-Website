// Information about Battleship, shown in the main content of index.html when
// the game is selected in the sidebar. js/games.js injects this string into
// <main id="mainContent">.

// The cells of one ship, e.g. shipCells(5) for the Carrier
const shipCells = (length) =>
    `<span class="info-fleet-cells" aria-hidden="true">${"<i></i>".repeat(length)}</span>`;

// Example of the board with hits and misses
const boardState = {
    // Carrier (5, across), hit twice
    12: "ship", 13: "hit", 14: "ship", 15: "hit", 16: "ship",
    // Battleship (4, down), hit once
    37: "ship", 47: "ship", 57: "hit", 67: "ship",
    // Cruiser (3, down) and Submarine (3, across), not hit
    51: "ship", 61: "ship", 71: "ship",
    84: "ship", 85: "ship", 86: "ship",
    // Destroyer (2, across), sunk
    31: "sunk", 32: "sunk",
    // Shots that missed
    4: "miss", 28: "miss", 43: "miss", 45: "miss", 60: "miss", 78: "miss", 99: "miss"
};

const boardCells = Array.from({ length: 100 }, (_, cell) =>
    `<span class="info-cell info-cell--${boardState[cell] ?? "water"}"></span>`
).join("");

export const info = `
<article class="info info-game">
  <div class="info-inner">

    <header class="info-hero">
      <div class="info-hero-text">
        <h1 class="info-title">Battleship</h1>
        <p class="info-lead">Hide your fleet on a 10×10 board, then take turns firing at your opponent's waters. Sink all five of their ships before they sink yours.</p>
        <dl class="info-meta">
          <div><dt>Players</dt><dd>2</dd></div>
          <div><dt>Board</dt><dd>10 × 10</dd></div>
          <div><dt>Fleet</dt><dd>5 ships</dd></div>
          <div data-if="turnSeconds"><dt>Move clock</dt><dd><span data-fill="turnSeconds"></span> s per shot</dd></div>
        </dl>
      </div>

      <figure class="info-figure info-figure--board">
        <div class="info-board info-board--bs" role="img" aria-label="Your own Battleship board in the middle of a game: five ships, three hits, seven misses and one sunk ship.">
          ${boardCells}
        </div>
        <figcaption>
          <ul class="info-legend">
            <li><span class="info-cell info-cell--ship"></span>Your ship</li>
            <li><span class="info-cell info-cell--miss"></span>Miss</li>
            <li><span class="info-cell info-cell--hit"></span>Hit</li>
            <li><span class="info-cell info-cell--sunk"></span>Sunk ship</li>
          </ul>
        </figcaption>
      </figure>
    </header>

    <section class="info-section">
      <h2 class="info-heading">How to play</h2>
      <ol class="info-steps info-steps--3">
        <li><strong>Place your fleet</strong><span>You have 60 seconds to place your fleat, Click a cell to place the next ship and press R to rotate it, or press Random to place the whole fleet. Press Ready when you are done.</span></li>
        <li><strong>Take turns firing</strong><span>On your turn, click a cell in the enemy waters. You see a hit or a miss, and then it is your opponent's turn.</span></li>
        <li><strong>Sink all five</strong><span>The list under the boards crosses off each enemy ship you sink. Sink all the ships and you win.</span></li>
      </ol>
    </section>

    <div class="info-grid">
      <section class="info-section">
        <h2 class="info-heading">The fleet</h2>
        <ul class="info-fleet">
          <li><span class="info-fleet-name">Carrier</span>${shipCells(5)}<span class="info-fleet-len">5 cells</span></li>
          <li><span class="info-fleet-name">Battleship</span>${shipCells(4)}<span class="info-fleet-len">4 cells</span></li>
          <li><span class="info-fleet-name">Cruiser</span>${shipCells(3)}<span class="info-fleet-len">3 cells</span></li>
          <li><span class="info-fleet-name">Submarine</span>${shipCells(3)}<span class="info-fleet-len">3 cells</span></li>
          <li><span class="info-fleet-name">Destroyer</span>${shipCells(2)}<span class="info-fleet-len">2 cells</span></li>
        </ul>
      </section>

      <section class="info-section">
        <h2 class="info-heading">Good to know</h2>
        <ul class="info-rules">
          <li>Ships cannot overlap, but they may touch. Click a placed ship to pick it up again.</li>
          <li>If the 60 seconds run out, the ships you have not placed are placed at random.</li>
          <li data-if="turnSeconds">You have <span data-fill="turnSeconds"></span> seconds for each shot. You will lose the game if the clock runs out on your turn.</li>
          <li>There are no draws, and Battleship has its own rating that starts at 500.</li>
        </ul>
      </section>
    </div>

  </div>
</article>
`;
