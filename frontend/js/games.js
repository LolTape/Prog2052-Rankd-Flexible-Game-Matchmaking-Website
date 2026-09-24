const games = document.querySelectorAll(".game");
const mainContent = document.querySelector("#mainContent");

games.forEach(game => {
    game.addEventListener("click", () => {

        // Removes .active attribute from all games
        games.forEach(g => {
            g.classList.remove("active");
        });

        // Makes the clicked game the active attribute
        game.classList.add("active");

        // Gets the game that was clicked
        const gameName = game.dataset.game;

        // Changes the main content of the page
        if (gameName === "tictactoe") {
            mainContent.innerHTML = `
                <h1>Tic tac toe</h1>
            `;
        }

        if (gameName === "battleship") {
            mainContent.innerHTML = `
                <h1>Battleship</h1>
            `;
        }
    });
});

export function renderGames(sidebar, content) {
    sidebar.innerHTML = `
        <p>TicTacToe</p>
        <p>BattleShip</p>
    `;
}

