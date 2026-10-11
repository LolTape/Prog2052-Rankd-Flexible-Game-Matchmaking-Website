export function searchForMatch(game) {
    if (!game) {
        console.error("No game selected");
        return;
    }
    if (game === "tictactoe") {
        window.location.href = "../tic-tac-toe/index.html";
        return;
    }

    console.log(game);
    //below is for testing temporary
}