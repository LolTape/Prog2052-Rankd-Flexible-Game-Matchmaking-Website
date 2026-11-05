[1mdiff --git a/backend/router/site/js/queue.js b/backend/router/site/js/queue.js[m
[1mindex e7963ce..9998f80 100644[m
[1m--- a/backend/router/site/js/queue.js[m
[1m+++ b/backend/router/site/js/queue.js[m
[36m@@ -16,7 +16,7 @@[m [mexport async function searchForMatch(game) {[m
             return;[m
         }[m
 [m
[31m-        if (game !== "tictactoe") {[m
[32m+[m[32m        if (game !== "ticTacToe") {[m
             console.error(`No game page is configured for "${game}"`);[m
             return;[m
         }[m
[1mdiff --git a/backend/router/site/js/tic-tac-toe.js b/backend/router/site/js/tic-tac-toe.js[m
[1mindex b0c7fc0..3294d32 100644[m
[1m--- a/backend/router/site/js/tic-tac-toe.js[m
[1m+++ b/backend/router/site/js/tic-tac-toe.js[m
[36m@@ -101,7 +101,7 @@[m [monMessage(message => {[m
             return;[m
         }[m
 [m
[31m-        if (message.game && message.game.toLowerCase() !== "tictactoe") {[m
[32m+[m[32m        if (message.game && message.game !== "ticTacToe") {[m
             console.error("Received session.ready for an unexpected game:", message.game);[m
             return;[m
         }[m
[36m@@ -150,7 +150,7 @@[m [masync function startGame() {[m
             throw new Error("The game URL is missing the sessionId query parameter");[m
         }[m
 [m
[31m-        if (game && game.toLowerCase() !== "tictactoe") {[m
[32m+[m[32m        if (game && game !== "ticTacToe") {[m
             throw new Error(`Unexpected game in URL: ${game}`);[m
         }[m
 [m
[36m@@ -228,7 +228,7 @@[m [mfunction sendMatchResult(winner, p1, p2) {[m
         sendMessage({[m
             type: "match_result",[m
             payload: {[m
[31m-                type: "tictactoe",[m
[32m+[m[32m                type: "ticTacToe",[m
                 winner: winner,[m
                 player1: p1,[m
                 player2: p2[m
[1mdiff --git a/backend/spillserver/internal/elo/eloUpdate.go b/backend/spillserver/internal/elo/eloUpdate.go[m
[1mindex d9660b8..caaa26e 100644[m
[1m--- a/backend/spillserver/internal/elo/eloUpdate.go[m
[1m+++ b/backend/spillserver/internal/elo/eloUpdate.go[m
[36m@@ -11,7 +11,7 @@[m [mimport ([m
 type GameType string[m
 [m
 const ([m
[31m-	GameTicTacToe  GameType = "tictactoe"[m
[32m+[m	[32mGameTicTacToe  GameType = "ticTacToe"[m
 	GameBattleship GameType = "battleship"[m
 )[m
 [m
