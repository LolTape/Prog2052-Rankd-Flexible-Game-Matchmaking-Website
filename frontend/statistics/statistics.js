const selectedGame = document.getElementById("selectedGame");
const winRate = document.getElementById("winRate");
const totalGamesPlayed = document.getElementById("gamesPlayed");
const historyList = document.getElementById("historyList");

window.addEventListener("game-selected", (event) => {
    const {gameId, gameName} = event.detail;

    selectedGameId = gameId;
    selectedGameName = gameName;

    clearTimeout(refreshTimer);
    refreshSelectedStatistics();
    // loadStatistics(gameId, gameName);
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

// Refreshes statistics for the user every 15 seconds.
async function refreshSelectedStatistics() {
    const gameId = selectedGameId;
    const gameName = selectedGameName;

    if (!gameId) {
        console.log("Game ID does not exist");
        return;
    }

    if (!document.hidden) {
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

        item.classList.add("history-item");

        const opponent = document.createElement("span");
        opponent.textContent = game.opponent;

        const result = document.createElement("span");
        result.textContent = game.result;

        result.classList.add(
            `result-${game.result.toLowerCase()}`
        );

        item.append(opponent, result);
        historyList.appendChild(item);
    });
}

// Updates statistics based on new received data
function updateStatistics(data, gameName) {
    // Add game name
    selectedGame.textContent = gameName;

    winRate.textContent = `${(data.winRate * 100).toFixed(1)}%`;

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