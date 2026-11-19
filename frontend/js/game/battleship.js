// Battleship. Loaded by js/game/main.js when the URL says ?game=battleship.

const SIZE = 10;
const FLEET = [
    { name: "Carrier", length: 5 },
    { name: "Battleship", length: 4 },
    { name: "Cruiser", length: 3 },
    { name: "Submarine", length: 3 },
    { name: "Destroyer", length: 2 }
];
const COLUMNS = "ABCDEFGHIJ";

// Time to place the ships. When it runs out, the ships that are left are
// placed at random and the player is marked as ready.
const PLACEMENT_SECONDS = 60;

function cellName(cell) {
    return `${COLUMNS[cell % SIZE]}${Math.floor(cell / SIZE) + 1}`;
}

// The cells a ship covers when its first cell is `start`, or null when it
// would stick out of the board.
function shipCells(start, length, horizontal) {
    const row = Math.floor(start / SIZE);
    const column = start % SIZE;

    if ((horizontal ? column : row) + length > SIZE) {
        return null;
    }

    return Array.from({ length }, (_, i) => start + (horizontal ? i : i * SIZE));
}

function boardMarkup(id, title) {
    const header = Array.from(COLUMNS, (letter) => `<span class="bs-label">${letter}</span>`).join("");
    let rows = "";

    for (let row = 0; row < SIZE; row++) {
        rows += `<span class="bs-label">${row + 1}</span>`;
        for (let column = 0; column < SIZE; column++) {
            const cell = row * SIZE + column;
            rows += `<button type="button" class="bs-cell" data-cell="${cell}" aria-label="${cellName(cell)}"></button>`;
        }
    }

    return `
        <div class="bs-board">
            <h2 class="bs-title">${title}</h2>
            <div class="bs-grid" id="${id}">
                <span class="bs-label"></span>${header}
                ${rows}
            </div>
        </div>
    `;
}

export function mount(ctx) {
    ctx.root.innerHTML = `
        <div class="bs-game">
            <div class="bs-boards">
                ${boardMarkup("bs-own", "Your fleet")}
                ${boardMarkup("bs-enemy", "Enemy waters")}
            </div>
            <div class="bs-placement">
                <span id="bs-next-ship"></span>
                <button type="button" id="bs-rotate">Rotate (R)</button>
                <button type="button" id="bs-random">Random</button>
                <button type="button" id="bs-clear">Clear</button>
                <button type="button" id="bs-ready" disabled>Ready</button>
            </div>
            <ul class="bs-fleet" id="bs-enemy-fleet" aria-label="Enemy ships left"></ul>
            <ul class="bs-legend" aria-label="What the colours and symbols mean">
                <li><span class="bs-cell ship"></span>Your ship</li>
                <li><span class="bs-cell miss"></span>Miss</li>
                <li><span class="bs-cell hit"></span>Hit</li>
                <li><span class="bs-cell hit sunk"></span>Sunk ship</li>
            </ul>
        </div>
    `;
    ctx.setPlayers("You", "Opponent");

    const ownGrid = ctx.root.querySelector("#bs-own");
    const enemyGrid = ctx.root.querySelector("#bs-enemy");
    const ownCells = [...ownGrid.querySelectorAll(".bs-cell")];
    const enemyCells = [...enemyGrid.querySelectorAll(".bs-cell")];
    const placement = ctx.root.querySelector(".bs-placement");
    const nextShipLabel = ctx.root.querySelector("#bs-next-ship");
    const rotateButton = ctx.root.querySelector("#bs-rotate");
    const randomButton = ctx.root.querySelector("#bs-random");
    const clearButton = ctx.root.querySelector("#bs-clear");
    const readyButton = ctx.root.querySelector("#bs-ready");
    const enemyFleet = ctx.root.querySelector("#bs-enemy-fleet");

    // "placing"  - I am placing my ships
    // "waiting"  - I am ready, the opponent is still placing
    // "playing"  - shots are being fired
    // "over"     - the game is decided or was stopped
    let phase = "placing";

    let connected = false;      // both players are in the session
    let myIndex = null;            // 0 or 1, player 0 shoots first
    const names = ["", ""];     // usernames by player index, for the result
    let opponentReady = false;
    let placementDeadline = null;

    // one entry per ship in FLEET, null while it is not placed.
    const ships = FLEET.map(() => null);    // { cells: number[], hits: Set<number> }
    let horizontal = true;

    let myTurn = false;
    let pendingShot = null;                 // cell I shot at and have no answer for yet
    const shotsFired = new Set();           // cells I have shot at
    const shotsReceived = new Set();        // cells the opponent has shot at
    const enemySunk = [];                   // lengths of the enemy ships I have sunk

    // placement

    function nextShip() {
        return ships.findIndex((ship) => ship === null);
    }

    function shipAt(cell) {
        return ships.findIndex((ship) => ship !== null && ship.cells.includes(cell));
    }

    function fits(cells) {
        return cells !== null && cells.every((cell) => shipAt(cell) === -1);
    }

    function clearPreview() {
        ownCells.forEach((cell) => cell.classList.remove("preview", "preview-bad"));
    }

    function renderPlacement() {
        ownCells.forEach((button, cell) => {
            button.classList.toggle("ship", shipAt(cell) !== -1);
        });

        const next = nextShip();
        nextShipLabel.textContent = next === -1
            ? "All ships placed. Click a ship to move it."
            : `Place your ${FLEET[next].name} (${FLEET[next].length})`;
        rotateButton.textContent = `Rotate (R): ${horizontal ? "horizontal" : "vertical"}`;
        readyButton.disabled = next !== -1;
    }

    function placeRandomly() {
        ships.forEach((ship, index) => {
            if (ship !== null) {
                return;
            }

            let cells;
            do {
                const start = Math.floor(Math.random() * SIZE * SIZE);
                cells = shipCells(start, FLEET[index].length, Math.random() < 0.5);
            } while (!fits(cells));

            ships[index] = { cells, hits: new Set() };
        });
    }

    function showPreview(cell) {
        clearPreview();
        const next = nextShip();
        if (phase !== "placing" || next === -1 || shipAt(cell) !== -1) {
            return;
        }

        const cells = shipCells(cell, FLEET[next].length, horizontal);
        if (fits(cells)) {
            cells.forEach((c) => ownCells[c].classList.add("preview"));
        } else {
            ownCells[cell].classList.add("preview-bad");
        }
    }

    function rotate() {
        if (phase !== "placing") {
            return;
        }
        horizontal = !horizontal;
        clearPreview();
        renderPlacement();
    }

    function onKeyDown(event) {
        // This function makes sure the letter R still works in the chat box
        const typing = event.target instanceof HTMLElement &&
            (event.target.tagName === "INPUT" || event.target.tagName === "TEXTAREA");
        if (!typing && (event.key === "r" || event.key === "R")) {
            rotate();
        }
    }

    function endPlacement() {
        clearPreview();
        placement.hidden = true;
        document.removeEventListener("keydown", onKeyDown);
        ownGrid.classList.remove("placing");
    }

    function startPlaying() {
        phase = "playing";
        enemyGrid.classList.add("active");
        renderEnemyFleet();
        setTurn(myIndex === 0);
    }

    function ready() {
        if (phase !== "placing" || nextShip() !== -1) {
            return;
        }

        endPlacement();
        phase = "waiting";

        if (!connected) {
            ctx.setStatus("Ships placed. Waiting for your opponent to connect...");
            return;
        }

        ctx.send({ type: "game.message", payload: { action: "ready" } });

        if (opponentReady) {
            startPlaying();
            return;
        }

        ctx.setStatus("Waiting for your opponent to place their ships...");
        // Show the opponent's remaining placement time
        const secondsLeft = Math.ceil((placementDeadline - Date.now()) / 1000);
        ctx.startTurn(false, Math.max(1, secondsLeft));
    }

    ownGrid.addEventListener("click", (event) => {
        const button = event.target.closest(".bs-cell");
        if (!button || phase !== "placing") {
            return;
        }

        const cell = Number(button.dataset.cell);
        const existing = shipAt(cell);

        if (existing !== -1) {
            // Clicking a placed ship picks it up again
            ships[existing] = null;
        } else {
            const next = nextShip();
            if (next === -1) {
                return;
            }

            const cells = shipCells(cell, FLEET[next].length, horizontal);
            if (!fits(cells)) {
                return;
            }
            ships[next] = { cells, hits: new Set() };
        }

        renderPlacement();
        showPreview(cell);
    });

    ownGrid.addEventListener("mouseover", (event) => {
        const button = event.target.closest(".bs-cell");
        if (button) {
            showPreview(Number(button.dataset.cell));
        }
    });
    ownGrid.addEventListener("focusin", (event) => {
        const button = event.target.closest(".bs-cell");
        if (button) {
            showPreview(Number(button.dataset.cell));
        }
    });
    ownGrid.addEventListener("mouseleave", clearPreview);

    rotateButton.addEventListener("click", rotate);
    document.addEventListener("keydown", onKeyDown);

    randomButton.addEventListener("click", () => {
        if (phase !== "placing") {
            return;
        }
        ships.fill(null);
        placeRandomly();
        renderPlacement();
    });

    clearButton.addEventListener("click", () => {
        if (phase !== "placing") {
            return;
        }
        ships.fill(null);
        renderPlacement();
    });

    readyButton.addEventListener("click", ready);

    // playing

    function renderEnemyFleet() {
        // Cross off one ship per sunk length (there are two ships of 3)
        const sunk = [...enemySunk];

        enemyFleet.replaceChildren(...FLEET.map((ship) => {
            const item = document.createElement("li");
            item.textContent = `${ship.name} (${ship.length})`;

            const index = sunk.indexOf(ship.length);
            if (index !== -1) {
                sunk.splice(index, 1);
                item.classList.add("sunk");
            }
            return item;
        }));
    }

    function setTurn(mine) {
        myTurn = mine;
        enemyGrid.classList.toggle("my-turn", mine);
        ctx.setStatus(mine ? "Your turn. Pick a cell in enemy waters" : "Your opponent's turn");
        ctx.startTurn(mine);
    }

    function finish(statusText) {
        phase = "over";
        myTurn = false;
        enemyGrid.classList.remove("my-turn");
        ctx.stopTimer();
        ctx.showHomeButton();
        if (statusText) {
            ctx.setStatus(statusText);
        }
    }

    function reportWin() {
        try {
            ctx.send({
                type: "match_result",
                payload: {
                    type: ctx.gameId,
                    winner: myIndex === 0 ? "player1" : "player2",
                    player1: names[0],
                    player2: names[1]
                }
            });
        } catch (error) {
            console.error("Could not send match result:", error);
        }
    }

    enemyGrid.addEventListener("click", (event) => {
        const button = event.target.closest(".bs-cell");
        if (!button || phase !== "playing" || !myTurn || pendingShot !== null) {
            return;
        }

        const cell = Number(button.dataset.cell);
        if (shotsFired.has(cell)) {
            return;
        }

        shotsFired.add(cell);
        pendingShot = cell;
        button.classList.add("pending");

        ctx.send({ type: "game.message", payload: { action: "fire", cell } });

        // The turn passes when the shot is fired. The answer to it is sent
        // by the opponent's page automatically.
        setTurn(false);
    });

    // The opponent shot at one of my cells.
    function receiveFire(cell) {
        const valid = Number.isInteger(cell) && cell >= 0 && cell < SIZE * SIZE;
        if (phase !== "playing" || myTurn || !valid || shotsReceived.has(cell)) {
            return;
        }

        shotsReceived.add(cell);

        const index = shipAt(cell);
        const hit = index !== -1;
        let sunk = null;
        let won = false;

        if (hit) {
            const ship = ships[index];
            ship.hits.add(cell);
            ownCells[cell].classList.add("hit");

            if (ship.hits.size === ship.cells.length) {
                sunk = ship.cells;
                sunk.forEach((c) => ownCells[c].classList.add("sunk"));
                won = ships.every((s) => s.hits.size === s.cells.length);
            }
        } else {
            ownCells[cell].classList.add("miss");
        }

        ctx.send({
            type: "game.message",
            payload: { action: "result", cell, hit, sunk, won }
        });

        if (won) {
            finish("All your ships are sunk. Your opponent wins");
            return;
        }

        setTurn(true);
        ctx.setStatus(`${hit ? (sunk ? "Your ship was sunk" : "Your ship was hit") : "Your opponent missed"} at ${cellName(cell)}. Your turn`);
    }

    // The opponent answered my shot.
    function receiveResult(message) {
        if (pendingShot === null || message.cell !== pendingShot || phase === "over") {
            return;
        }

        const cell = pendingShot;
        pendingShot = null;

        const button = enemyCells[cell];
        button.classList.remove("pending");
        button.classList.add(message.hit ? "hit" : "miss");

        const sunk = Array.isArray(message.sunk) &&
            message.sunk.length <= FLEET[0].length &&
            message.sunk.every((c) => Number.isInteger(c) && c >= 0 && c < SIZE * SIZE)
            ? message.sunk
            : null;

        if (message.hit && sunk) {
            sunk.forEach((c) => enemyCells[c].classList.add("hit", "sunk"));
            enemySunk.push(sunk.length);
            renderEnemyFleet();
        }

        if (message.won) {
            finish("You sank the whole fleet. You win");
            reportWin();
            return;
        }

        ctx.setStatus(`${message.hit ? (sunk ? "Hit and sunk" : "Hit") : "Miss"} at ${cellName(cell)}. Your opponent's turn`);
    }

    ownGrid.classList.add("placing");
    renderPlacement();
    renderEnemyFleet();

    return {
        onReady({ playerIndex, username, opponent }) {
            if (connected) {
                return;
            }

            connected = true;
            myIndex = playerIndex;
            names[playerIndex] = username;
            names[1 - playerIndex] = opponent;

            if (username && opponent) {
                ctx.setPlayers(username, opponent);
            }

            placementDeadline = Date.now() + PLACEMENT_SECONDS * 1000;

            if (phase === "waiting") {
                // I pressed Ready before the opponent had joined
                ctx.send({ type: "game.message", payload: { action: "ready" } });
                ctx.setStatus("Waiting for your opponent to place their ships...");
                ctx.startTurn(false, PLACEMENT_SECONDS);
                return;
            }

            ctx.setStatus("Place your ships, then press Ready");
            ctx.startTurn(true, PLACEMENT_SECONDS);
        },

        onGameMessage(message) {
            if (!message || phase === "over") {
                return;
            }

            if (message.action === "ready" && !opponentReady) {
                opponentReady = true;
                if (phase === "waiting") {
                    startPlaying();
                }
            }

            if (message.action === "fire") {
                receiveFire(message.cell);
            }

            if (message.action === "result") {
                receiveResult(message);
            }
        },

        onTurnTimeout({ mine }) {
            if (phase === "placing") {
                placeRandomly();
                renderPlacement();
                ready();
                return;
            }

            if (phase === "over") {
                return;
            }

            // Running out of time loses the game (during shooting)
            if (mine) {
                finish("You ran out of time. Your opponent wins");
                return;
            }

            finish("Your opponent ran out of time. You win");
            reportWin();
        },

        onGameOver() {
            if (phase !== "over") {
                endPlacement();
                finish("Game over");
            }
        },

        onOpponentDisconnected() {
            endPlacement();
            finish();
        }
    };
}
