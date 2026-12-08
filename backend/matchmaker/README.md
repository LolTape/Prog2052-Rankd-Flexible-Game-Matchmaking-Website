# Matchmaker

The responsibility of this server is to match players waiting in the queue into a game. The matchmaking process is based on an ELO rating system, which aims to create the fairest matches possible. Ideally, this means that Player 1 and Player 2 each have a 50% chance of winning.

# Deployment

To deploy the server, you first need to create a `.env` file with the following structure:

```env
COUCHDB_URL=couchdb url
COUCHDB_USER=couchdb username
COUCHDB_PASSWORD=couchdb password

SpillserverURL=match url for the game server
```

The `.env` file must be placed in the root directory of the application.

Once the environment file is configured, you can build a Docker image to run the application. First, navigate to the application directory and execute the following command:

```bash
docker build -t matchmaker:v3.1.6 .
```

After the image has been built successfully, start the container using:

```bash
docker run -d \
  --name matchmaker-v3.1.6-Battleship \
  -e PORT=9090 \
  --env-file "$PWD/.env" \
  -v "$PWD/.env:/app/.env:ro" \
  -p 9090:9090 \
  --restart unless-stopped \
  matchmaker:v3.1.6
```

Once the Docker container has been created and started, you can monitor its logs to verify that everything is working as expected:

```bash
docker logs -f matchmaker-v3.1.6-Battleship
```

**Note:** A separate matchmaker instance must be deployed for each game. Make sure that each instance is configured to connect to the correct port on its corresponding game server. This ensures that players are matched with other players participating in the same game.