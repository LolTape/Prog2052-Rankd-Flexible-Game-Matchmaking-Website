const cells = document.querySelectorAll(".game-board button");
const gameStatus = document.getElementById("game-status");
const rematchButton = document.getElementById("rematch-button");
const themeToggle = document.getElementById("theme-toggle");

let currentPlayer = "X";
let gameOver = false;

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

cells.forEach((cell) => {
    cell.addEventListener("click", () => {
        if (gameOver) {
            return;
        }

        if (cell.textContent !== "") {
            return;
        }

        cell.textContent = currentPlayer;

        const winner = checkWins(cells);

        if (winner !== "") {
            gameStatus.textContent = `Player ${winner} wins`;
            gameOver = true;
            return;
        }

        if (checkDraw()) {
            gameStatus.textContent = "It's a draw!";
            gameOver = true;
            return;
        }

        if (currentPlayer === "X") {
            currentPlayer = "O";
        }
        else {
            currentPlayer = "X";
        }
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