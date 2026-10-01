import { establishMatch } from "./match.js";



export function searchForMatch(game) {
    if (!game) {
        console.error("No game selected");
        return;
    }


    console.log(game);
    //below is for testing temporary
    establishMatch();
    }