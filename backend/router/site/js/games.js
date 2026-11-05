import { searchForMatch } from "./queue.js";

const games = document.querySelectorAll(".game");
const mainContent = document.querySelector("#mainContent");


const matchingButton = document.getElementById("searchForMatch-btn");

let selectedGame = null;

games.forEach(game => {
    game.addEventListener("click", () => {

        // Removes .active attribute from all games
        games.forEach(g => {
            g.classList.remove("active");
        });

        // Makes the clicked game the active attribute
        game.classList.add("active");

        // Gets the game that was clicked
        selectedGame = game.dataset.game;

        updateSelectedGameElo(selectedGame);

        // Changes the main content of the page
        if (selectedGame === "tictactoe") {
            mainContent.innerHTML = `
                <h1>Tic tac toe</h1>
            `;
        }

        if (selectedGame === "battleship") {
            mainContent.innerHTML = `
                <h1>Battleship</h1>
            `;
        }
    });
});

console.log(selectedGame);
matchingButton.addEventListener("click", () => {
    searchForMatch(selectedGame);
});

export function renderGames(sidebar, content) {
    sidebar.innerHTML = `
        <p>TicTacToe</p>
        <p>BattleShip</p>
    `;
}

async function updateSelectedGameElo(game) {
    const response = await fetch("/api/me", {
        credentials: "same-origin"
    });

    if (!response.ok) {
        return;
    }

    const profile = await response.json();
    const elo = profile.elo?.[game]?.elo;

    document.getElementById("selected-game-name").textContent =
        game === "tictactoe" ? "Tic-tac-toe" :
        game === "battleship" ? "Battleship" :
        "Unknown game";

    document.getElementById("selected-game-elo-value").textContent =
        elo ?? "--";
}