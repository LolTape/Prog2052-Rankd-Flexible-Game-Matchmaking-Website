let conn = null;

export function establishMatch() {

    if(window["WebSocket"]) {
        console.log("supports websockets");
        // connects to ws short for websocket
       conn = new WebSocket("ws://" + document.location.host + "/ws");
        
    }

    else {
        alert('browser does not support websockets');
    }


}
    