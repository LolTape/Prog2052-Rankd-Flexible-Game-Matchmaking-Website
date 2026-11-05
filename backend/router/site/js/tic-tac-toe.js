import { connect, sendMessage, onMessage } from "./websocket.js";

const cells = document.querySelectorAll(".game-board button");
const gameStatus = document.getElementById("game-status");
const rematchButton = document.getElementById("rematch-button");
const themeToggle = document.getElementById("theme-toggle");

let myMark = null;
let currentPlayer = "X";
let gameOver = false;
let mePlayer;
let opponent;
const params = new URLSearchParams(window.location.search);
const sessionId = params.get("sessionId");
const game = params.get("game");

const wins = [
    [0, 1, 2], [3, 4, 5], [6, 7, 8], // rows
    [0, 3, 6], [1, 4, 7], [2, 5, 8], // columns
    [0, 4, 8], [2, 4, 6]            // diagonals
];

function checkWins(cells) {
    for (let i = 0; i < wins.length; i++) {
        let cell1 = cells[wins[i][0]];
        let cell2 = cells[wins[i][1]];
        let cell3 = cells[wins[i][2]];

        if (cell1.textContent != "" &&
            cell1.textContent === cell2.textContent &&
            cell2.textContent === cell3.textContent) {
            return cell1.textContent;
        }
    }
    return ""
}

cells.forEach((cell, index) => {
    cell.addEventListener("click", () => {
        if (gameOver || myMark !== currentPlayer) {
            return;
        }

        if (cell.textContent !== "") {
            return;
        }

        sendMessage({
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

rematchButton.addEventListener("click", () => {
    cells.forEach((cell) => {
        cell.textContent = "";
    });
    gameStatus.textContent = "";
});

function checkDraw() {
    for (const cell of cells) {
        if (cell.textContent === "")
            return false;
    }
    return true;
}


themeToggle.addEventListener("click", () => {
    document.body.classList.toggle("darkmode");
    document.querySelector("#page-top").classList.toggle("darkmode")

    if (document.body.classList.contains("darkmode")) {
        themeToggle.textContent = "Light mode";
    }
    else {
        themeToggle.textContent = "Dark mode";

    }
});




onMessage(message => {
    if (message.type === "session.waiting") {
        gameStatus.textContent = "Waiting for your opponent to connect...";
    }

    if (message.type === "session.ready") {
        if (message.sessionId !== sessionId) {
            console.error("Received session.ready for an unexpected session");
            return;
        }

        if (message.game && message.game.toLowerCase() !== "tictactoe") {
            console.error("Received session.ready for an unexpected game:", message.game);
            return;
        }

        myMark = message.playerIndex === 0 ? "X" : "O";
        currentPlayer = "X";

        mePlayer = message.playerUsername;
        opponent = message.opponent;

        console.log("Session ready: ", {
            sessionId,
            playerIndex: message.playerIndex,
            myMark,
            mePlayer,
            opponent
        });


        gameStatus.textContent = `You are ${myMark}`;
    }

    if (message.type === "game.message") {
        const move = message.payload;

        if (move.action === "move") {
            makeMove(move.cell, move.mark, false);
        }
    }

    if (message.type === "game_over") {
        gameOver = true;
        if (!/wins|draw/.test(gameStatus.textContent)) {
            gameStatus.textContent = "Game over";
        }
    }

    if (message.type === "session.opponent_disconnected") {
        gameStatus.textContent = "Your opponent disconnected";
    }
})

async function startGame() {
    try {
        if (!sessionId) {
            throw new Error("The game URL is missing the sessionId query parameter");
        }

        if (game && game.toLowerCase() !== "tictactoe") {
            throw new Error(`Unexpected game in URL: ${game}`);
        }

        const response = await fetch("/api/me", {
            method: "GET",
            credentials: "same-origin"
        });

        if (response.status === 401) {
            window.location.href = "/login/";
            return;
        }

        if (!response.ok) {
            throw new Error("Failed to fetch user");
        }

        const profile = await response.json();

        if (typeof profile.username !== "string" || profile.username.trim() === "") {
            throw new Error("Username is missing from user profile");
        }

        const path = `play/${encodeURIComponent(sessionId)}`;
        await connect(path);

        gameStatus.textContent = "Connected. Waiting for your opponent...";
        console.log("Connected to match as:", profile.username);
    }
    catch(error) {
        console.error("Connection failed: ", error);
    }
}

startGame();

// Reporter er brukeren som gjør trekket, dette vil si at kun vinneren vil sende in en beskjed om at han har vunnet (sendMatchResult).
function makeMove(index, mark, reporter = false) {
    if (gameOver || cells[index].textContent !== "") {
        return;
    }

    // TODO: Legg til funksjonalitet for muligens rematch?

    cells[index].textContent = mark;

    const winner = checkWins(cells);

    if (winner !== "") {
        gameStatus.textContent = `Player ${winner} wins`;
        gameOver = true;

        if (reporter) sendMatchResult(winner === "X" ? "player1" : "player2", myMark === "X" ? mePlayer : opponent, myMark !== "X" ? mePlayer : opponent);
        return;
    }

    if (checkDraw()) {
        gameStatus.textContent = "It's a draw!";
        gameOver = true;

        if (reporter) sendMatchResult("draw", myMark === "X" ? mePlayer : opponent, myMark !== "X" ? mePlayer : opponent);
        return;
    }

    if (currentPlayer === "X") {
        currentPlayer = "O";
    }
    else {
        currentPlayer = "X";
    }
}

function sendMatchResult(winner, p1, p2) {
    try {
        sendMessage({
            type: "match_result",
            payload: {
                type: "tictactoe",
                winner: winner,
                player1: p1,
                player2: p2
            }
        });
    } catch (error) {
        console.error("Could not send match result:", error);

    }
}