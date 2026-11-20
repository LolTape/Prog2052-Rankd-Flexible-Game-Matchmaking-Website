// Information about the site and the concept, shown in the main content of
// index.html while no game is selected. js/games.js injects this string into
// <main id="mainContent">.
// The numbers in the text come from the backend, and we have to update them here if the code
// changes:
//   starting rating   backend/logic/internal/auth/register.go        (startingElo)
//   search window     backend/matchmaker/internal/queue/queue.go     (allowedDifference)
//   K-factor steps    backend/spillserver/internal/elo/elo.go        (DecideK)
//
// The search window in the figure: the matchmaker accepts an opponent when your
// chance of winning is within 50% +/- 10%, and adds 10 points for every 20
// seconds you wait. A win chance p is a rating gap of 400 * log10(p / (1 - p)):
//   60% -> 70 points, 70% -> 147, 80% -> 241, 90% -> 382.
// The width of each bar (--w) is that gap as a share of 400 points.
// We were helped by AI to make this figure

export const info = `
<article class="info info-home">
  <div class="info-inner">

    <header class="info-hero">
      <div class="info-hero-text">
        <h1 class="info-title">Short games against players at your level.</h1>
        <p class="info-lead">Rankd is a matchmaking platform for quick player-versus-player games in the browser. You have a separate Elo rating for every game, and the matchmaker uses it to find you an opponent of similar skill.</p>
        <dl class="info-meta">
          <div><dt>Starting rating</dt><dd>500</dd></div>
          <div><dt>Players per game</dt><dd>2</dd></div>
          <div><dt>Rating system</dt><dd>Elo, per game</dd></div>
        </dl>
      </div>

      <figure class="info-figure">
        <div class="info-window" role="img" aria-label="How the matchmaker widens its search while you wait. It starts with opponents within about 70 rating points of you, which is a 40 to 60 percent chance of winning. After 20 seconds it accepts about 147 points, after 40 seconds about 241 points, and after 60 seconds about 382 points. After 80 seconds it matches you with anyone in the queue.">
          <div class="info-window-head"><span>Waited</span><span>Opponent ratings searched</span><span>Rating gap</span></div>
          <div class="info-window-rows">
            <div class="info-window-row"><span class="info-window-time">0 s</span><span class="info-window-track"><span class="info-window-bar" style="--w:17.6%"></span></span><span class="info-window-range">±70</span></div>
            <div class="info-window-row"><span class="info-window-time">20 s</span><span class="info-window-track"><span class="info-window-bar" style="--w:36.8%"></span></span><span class="info-window-range">±147</span></div>
            <div class="info-window-row"><span class="info-window-time">40 s</span><span class="info-window-track"><span class="info-window-bar" style="--w:60.2%"></span></span><span class="info-window-range">±241</span></div>
            <div class="info-window-row"><span class="info-window-time">60 s</span><span class="info-window-track"><span class="info-window-bar" style="--w:95.4%"></span></span><span class="info-window-range">±382</span></div>
            <div class="info-window-row info-window-row--any"><span class="info-window-time">80 s</span><span class="info-window-track"><span class="info-window-bar" style="--w:100%"></span></span><span class="info-window-range">Anyone</span></div>
          </div>
        </div>
        <figcaption>The search starts with opponents you have a 40–60% chance of beating, and widens every 20 seconds you wait in the queue.</figcaption>
      </figure>
    </header>

    <section class="info-section">
      <h2 class="info-heading">How it works</h2>
      <ol class="info-steps">
        <li><strong>Pick a game</strong><span>Choose a game in the list on the left.</span></li>
        <li><strong>Search for a match</strong><span>Press Search for match at the bottom. The matchmaker looks for an opponent near your rating in that game.</span></li>
        <li><strong>Play</strong><span>When a match is found you go straight into a live game in the browser.</span></li>
        <li><strong>Your rating updates</strong><span>Win, lose or draw, your rating for that game changes when the match ends.</span></li>
      </ol>
    </section>

    <div class="info-grid">
      <section class="info-section">
        <h2 class="info-heading">Your rating</h2>
        <ul class="info-rules">
          <li>Everyone starts at 500 in each game.</li>
          <li>Your rating is separate for each game.</li>
          <li>Beating a higher-rated player earns more than beating a lower-rated one. A draw counts as half a win.</li>
        </ul>
        <figure class="info-figure">
          <div class="info-ladder" role="img" aria-label="Rating points at stake per game: up to 50 in your first 10 games, up to 30 in games 11 to 50, and up to 20 after that.">
            <div class="info-ladder-step"><span class="info-ladder-plot"><strong>50</strong><span class="info-ladder-bar" style="--k:50"></span></span><span class="info-ladder-label">Games 1–10</span></div>
            <div class="info-ladder-step"><span class="info-ladder-plot"><strong>30</strong><span class="info-ladder-bar" style="--k:30"></span></span><span class="info-ladder-label">Games 11–50</span></div>
            <div class="info-ladder-step"><span class="info-ladder-plot"><strong>20</strong><span class="info-ladder-bar" style="--k:20"></span></span><span class="info-ladder-label">Game 51 onward</span></div>
          </div>
          <figcaption>The most rating points one game can move. Early games move your rating the most, so you settle near your level quickly.</figcaption>
        </figure>
      </section>

      <section class="info-section">
        <h2 class="info-heading">Games</h2>
        <!-- js/games.js makes one copy of the template for every game in the database -->
        <ul class="info-games" data-fill-list="games">
          <template>
            <li>
              <button type="button" class="info-game-card">
                <span class="info-game-text">
                  <span class="info-game-name" data-fill="name"></span>
                  <span class="info-game-desc" data-fill="description"></span>
                </span>
                <span class="info-game-facts">
                  <span data-if="turnSeconds"><span data-fill="turnSeconds"></span> s per move</span>
                  <span class="info-game-soon" data-if="comingSoon">Coming soon</span>
                </span>
              </button>
            </li>
          </template>
        </ul>
        <p class="info-note">Select a game to read its rules. More games can be added without changing the rest of the site.</p>
      </section>
    </div>

  </div>
</article>
`;
