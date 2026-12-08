# Matchmaker

The responsibility of this server is to match players waiting in the queue into a game. The matchmaking process is based on an ELO rating system, which aims to create the fairest matches possible. Ideally, this means that Player 1 and Player 2 each have a 50% chance of winning.

# Deployment

To deploy the server, you first need to create a `.env` file with the following structure:

```env
COUCHDB_URL=couchdb url
COUCHDB_USER=couchdb username
COUCHDB_PASSWORD=couchdb password
```

The `.env` file must be placed in the root directory of the application.

The Matchmaker retrieves the Spillserver address directly from the database.

## Building the Docker image

Navigate to the application directory and build the Docker image:

```bash
docker build -t matchmaker:v3.1.6 .
```

## Running the Docker container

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

## Adding to config
After starting the matchmaker, add its public address and port to the "matchmaker" array in the config/servers CouchDB document. For example:
```
  "matchmaker": [
    "192.168.0.191:8080",
    "192.168.0.191:9090"
  ],
  "matchmakertype": [
    "ticTacToe",
    "battleship"
  ],
```

## Checking logs

Once the Docker container has been created and started, you can monitor its logs to verify that everything is working as expected:

```bash
docker logs -f matchmaker-v3.1.6-Battleship
```

## Important notes

A separate Matchmaker instance must be deployed for each game. Make sure each instance uses the correct port configuration to avoid conflicts with other running instances.