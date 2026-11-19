// Tic-tac-toe. Loaded by js/game/main.js when the URL says ?game=ticTacToe.
//
// A game module exports mount(ctx). It draws itself into ctx.root and returns
// the handlers it needs (all optional):
//   onReady({ playerIndex, username, opponent })  - both players are connected
//   onGameMessage(payload)                        - the opponent sent a game.message
//   onGameOver()                                  - the server ended the match
//   onRematch()                                   - the rematch button was clicked
//   onTurnTimeout({ mine })                       - the move timer ran out
//
// ctx gives it: root, sessionId, gameId, setStatus(text),
// setPlayers(first, second), send(message), startTurn(mine) and stopTimer().

const wins = [
    [0, 1, 2], [3, 4, 5], [6, 7, 8], // rows
    [0, 3, 6], [1, 4, 7], [2, 5, 8], // columns
    [0, 4, 8], [2, 4, 6]            // diagonals
];

export function mount(ctx) {
    ctx.root.innerHTML = `
        <div class="game-board">
            ${Array.from({ length: 9 }, (_, i) =>
        `<button aria-label="Cell ${i + 1}"></button>`).join("")}
        </div>
    `;
    ctx.setPlayers("Player X", "Player O");

    const cells = ctx.root.querySelectorAll(".game-board button");

    let myMark = null;
    let currentPlayer = "X";
    let gameOver = false;
    let resultShown = false;
    let mePlayer;
    let opponent;


    function updateTurn() {
    const mine = currentPlayer === myMark;

    ctx.setStatus(
        mine
            ? `YOUR TURN — play ${myMark}`
            : `OPPONENT'S TURN — you are ${myMark}`
    );

    ctx.startTurn(mine);
    }

    function checkWins() {
        for (const [a, b, c] of wins) {
            if (cells[a].textContent !== "" &&
                cells[a].textContent === cells[b].textContent &&
                cells[b].textContent === cells[c].textContent) {
                return cells[a].textContent;
            }
        }
        return "";
    }

    function checkDraw() {
        for (const cell of cells) {
            if (cell.textContent === "")
                return false;
        }
        return true;
    }

    function sendMatchResult(winner) {
        try {
            ctx.send({
                type: "match_result",
                payload: {
                    type: ctx.gameId,
                    winner: winner,
                    player1: myMark === "X" ? mePlayer : opponent,
                    player2: myMark !== "X" ? mePlayer : opponent
                }
            });
        } catch (error) {
            console.error("Could not send match result:", error);
        }
    }

    // Reporter er brukeren som gjør trekket, dette vil si at kun vinneren vil sende in en beskjed om at han har vunnet (sendMatchResult).
    function makeMove(index, mark, reporter = false) {
        if (gameOver || cells[index].textContent !== "") {
            return;
        }

        // TODO: Legg til funksjonalitet for muligens rematch? Nei, endre rematch knappen til en home knapp

        cells[index].textContent = mark;

        const winner = checkWins();

        if (winner !== "") {
            ctx.setStatus(`Player ${winner} wins`);
            gameOver = true;
            resultShown = true;
            ctx.stopTimer();

            if (reporter) sendMatchResult(winner === "X" ? "player1" : "player2");
            return;
        }

        if (checkDraw()) {
            ctx.setStatus("It's a draw!");
            gameOver = true;
            resultShown = true;
            ctx.stopTimer();

            if (reporter) sendMatchResult("draw");
            return;
        }

        currentPlayer = currentPlayer === "X" ? "O" : "X";
        updateTurn();
    }

    cells.forEach((cell, index) => {
        cell.addEventListener("click", () => {
            if (gameOver || myMark !== currentPlayer) {
                return;
            }

            if (cell.textContent !== "") {
                return;
            }

            ctx.send({
                type: "game.message",
                payload: {
                    action: "move",
                    cell: index,
                    mark: myMark
                }
            });

            makeMove(index, myMark, true);
        });
    });

    return {
        onReady({ playerIndex, username, opponent: opponentName }) {
            myMark = playerIndex === 0 ? "X" : "O";
            currentPlayer = "X";

            mePlayer = username;
            opponent = opponentName;

            console.log("Session ready: ", {
                sessionId: ctx.sessionId,
                playerIndex,
                myMark,
                mePlayer,
                opponent
            });

            updateTurn();
        },

        // Running out of time loses the game. Like a normal win, the winner
        // is the one who reports the result to the server.
        onTurnTimeout({ mine }) {
            if (gameOver) {
                return;
            }

            gameOver = true;
            resultShown = true;

            // The player whose clock ran out loses.
            const iAmX = myMark === "X";
            const xWins = mine ? !iAmX : iAmX;

            ctx.setStatus(mine
                ? "You ran out of time. Your opponent wins"
                : "Your opponent ran out of time. You win");
            sendMatchResult(xWins ? "player1" : "player2");
        },

        onGameMessage(move) {
            if (move.action === "move") {
                makeMove(move.cell, move.mark, false);
            }
        },

        onGameOver() {
            gameOver = true;
            if (!resultShown) {
                ctx.setStatus("Game over");
            }
        },

        onRematch() {
            cells.forEach((cell) => {
                cell.textContent = "";
            });
            ctx.setStatus("");
            resultShown = false;
        }
    };


}
