# Business logic
This server includes APIs responsible for authentication and registration of users,
creation and maintanence of statistics and getting all available games in the database. 

## Endpoints
| Method | Endpoint | Purpose |
|--------|----------|---------|
| POST | /api/login | Logs in and creates a session cookie |
| POST | /api/logout | Logs a user out and deletes the session|
| GET | /api/me | Returns the current user's profile and ELO ratings|
| POST | /api/register | Registers a user |
| GET | /api/statistics?game_id=<game_id> | Returns match statistics for the current user |
| GET | /api/games | Returns all games from the games database |
| POST | /api/password | Changes the current user's password | 
| DELETE | /api/account | Deletes teh current user's account |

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
docker build -t logic:v1 .
```

Once the image is successfully built, you can run your docker image:
```
docker run -d \
    --name logic_v1 \
    --env-file  "$PWD/.env" \
    -p 8080:8080 \
    --restart unless-stopped \
    logic:v1
```

Once the docker container has been created, you can check the logs to see if everything works as it should:
```
docker logs -f logic_v1
```

You should get a result:
```
2026/11/24 16:42:31 Starting server, current time:  2026-11-24 16:42:31.495487595 +0000 UTC m=+0.000011761
2026/11/24 16:42:31 $PORT has been set: 8080
2026/11/24 16:42:31 Successfully connected to CouchDB
2026/11/24 16:42:31 Starting server on port 8080 ...
```

## Adding to config
After starting the logic server, add its public address and port to the "logikk" array in the config/servers CouchDB document. For example:
```
 "logikk": [
    "192.168.0.13:8080"
  ]
```





