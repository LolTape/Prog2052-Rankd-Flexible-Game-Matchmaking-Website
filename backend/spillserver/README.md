# Game server
This server is responsible for initiating websockets required for players to have a live multiplayer interaction. 
It also includes a chat system in the game page, and is responsible for the ELO score changes after a match is completed. 

## Endpoints

| Method | Endpoint | Purpose |
|--------|----------|---------|
| POST | /match | Creates a match in the matchlogg database. Used internally by the Matchmaker
| GET / Websocket | /play/{matchID} | Connects an authenticated player to an existing match. Used by the Router.

## Deployment
For deploying the server, you need to have a .env file that has a structure of:
```
# CouchDB host only; :5984 is added by the code
COUCHDB_URL=10.0.0.20
COUCHDB_USER=your_couchdb_username
COUCHDB_PASSWORD=the_password_here
```

The file should be in the same folder as the Dockerfile.

Once you have the .env file in place, you can start by building your docker image. We used
Docker for this, but its possible to also use Docker Compose. An example of implementing it in docker looks like this:
```
docker build -t gameserver:v1 .
```

Once the image is successfully built, you can run your docker image:
```
docker run -d \
    --name gameserver_v1 \
    -e PORT=8080 \
    --env-file  "$PWD/.env" \
    -p 8080:8080 \
    --restart unless-stopped \
    gameserver:v1
```

Once the docker container has been created, you can check the logs to see if everything works as it should:
```
docker logs -f gameserver_v1
```

You should get a result:
```
2026/11/22 14:54:48 Starting server, current time:  2026-11-22 14:54:48.947852501 +0000 UTC m=+0.000161892
2026/11/22 14:54:48 $PORT has been set:  8080
2026/11/22 14:54:48 Starting server on port 8080 ...
```

Note that for each game, you should have run a seperate container on a seperate port.

## Adding to config
After starting the game server, add its public address and port to the "spillserver" array in the config/servers CouchDB document. For example:
```
 "spillserver": [
    "10.10.0.13:8080",
    "10.10.0.13:9090"
  ]

  "spillservertype": [
    "ticTacToe",
    "battleship"
  ]
```
The matchmaker reads this to find a server for the game. The address must include the reachable IP and port. 


