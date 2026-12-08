const selectedGame = document.getElementById("selectedGame");
const winRate = document.getElementById("winRate");
const winRateBar = document.getElementById("winRateBar");
const totalGamesPlayed = document.getElementById("gamesPlayed");
const historyList = document.getElementById("historyList");
const statisticsView = document.getElementById("statistics-view");

// js/games.js sends this when a game is picked in the sidebar
window.addEventListener("game-selected", (event) => {
    const {gameId, gameName} = event.detail;

    selectedGameId = gameId;
    selectedGameName = gameName;

    clearTimeout(refreshTimer);
    refreshSelectedStatistics();
    // loadStatistics(gameId, gameName);
});

// js/games.js sends this when the user goes back to the home page, so no game is picked
window.addEventListener("game-deselected", () => {
    selectedGameId = null;
    selectedGameName = null;
    clearTimeout(refreshTimer);

    selectedGame.textContent = "Select a game";
    winRate.textContent = "0%";
    winRateBar.style.width = "0";
    totalGamesPlayed.textContent = "0";
    historyList.replaceChildren();
});

// js/games.js sends this when the user switches between the games view and the
// statistics view. The statistics are fetched as soon as the view is opened.
window.addEventListener("view-changed", (event) => {
    if (event.detail.view === "statistics") {
        clearTimeout(refreshTimer);
        refreshSelectedStatistics();
    }
});

// Track the current gameID
let selectedGameId = null;
let refreshTimer = null;
let selectedGameName = null;

// Loads the statistics that is displayed.
async function loadStatistics(gameId, gameName) {
    selectedGameId = gameId;
    const query = new URLSearchParams({ game_id: gameId})
    try {
        const response = await fetch(
            `/api/statistics?${query}`, {
                method: "GET",
                credentials: "same-origin",
            }
        );

        if (response.status === 401) {
            window.location.href = "/login/";
            return;
        }

        if (!response.ok) {
            throw new Error(`Failed to fetch statistics: ${response.status}`);
        }

        const statistics = await response.json();
        if (selectedGameId !== gameId) {
            return;
        }
        updateStatistics(statistics, gameName);
    } 
    catch (error) {
        if (selectedGameId !== gameId) {
            console.log("SelectedGameId is not equal to gameId")
            return;
        }
        console.error("Could not load statistics: ", error);
        historyList.replaceChildren();
        selectedGame.textContent = `${gameName} - could not load statistics`;
    }
}

// Refreshes statistics for the user every 15 seconds, while the statistics view is showing.
async function refreshSelectedStatistics() {
    const gameId = selectedGameId;
    const gameName = selectedGameName;

    if (!gameId) {
        console.log("Game ID does not exist");
        return;
    }

    if (!document.hidden && !statisticsView.hidden) {
        await loadStatistics(gameId, gameName);
    }

    if (selectedGameId === gameId) {
        refreshTimer = setTimeout(refreshSelectedStatistics, 15000);
    }
}

// Updates history in case a new match has been added
function updateHistory(history) {
    historyList.replaceChildren();

    historyList.innerHTML = "";
    history.forEach(game => {
        const item = document.createElement("div");

        // history-win, history-loss or history-draw decides the colour of the edge on the left
        item.classList.add("history-item", `history-${game.result.toLowerCase()}`);

        const opponent = document.createElement("span");
        opponent.textContent = game.opponent;

        const result = document.createElement("span");
        result.textContent = game.result;

        result.classList.add(
            "history-result",
            `result-${game.result.toLowerCase()}`
        );

        const eloChanges = document.createElement("div");
        eloChanges.classList.add("history-elos");

        const userElo = document.createElement("span");
        userElo.textContent = game.userElo
            ? `You: ${game.userElo.old} → ${game.userElo.new}`
            : "You: Elo unavailable";

        const opponentElo = document.createElement("span");
        opponentElo.textContent = game.opponentElo
            ? `${game.opponent}: ${game.opponentElo.old} → ${game.opponentElo.new}`
            : `${game.opponent}: Elo unavailable`;

        eloChanges.append(userElo, opponentElo);
        item.append(opponent, result, eloChanges);
        historyList.appendChild(item);
    });
}

// Updates statistics based on new received data
function updateStatistics(data, gameName) {
    // Add game name
    selectedGame.textContent = gameName;

    winRate.textContent = `${(data.winRate * 100).toFixed(1)}%`;

    // The bar under the number fills to the presentage, kept between 0 and 100%
    const share = Math.min(Math.max(Number(data.winRate) || 0, 0), 1);
    winRateBar.style.width = `${share * 100}%`;

    totalGamesPlayed.textContent = data.totalGamesPlayed;    

    // The history between the players (matchlog in our case)
    updateHistory(data.matches);
}

// TODO: Add the game based on the sidebar
document.querySelectorAll(".gameId").forEach(button => {
    button.addEventListener("click", () => {
        const gameId = button.dataset.gameId;

        loadStatistics(gameId);
    })
})