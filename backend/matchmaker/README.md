# Matchmaker
Denne serveren har som ansvar å matche spillere som sitter i kø inn i en match. Denne matchingen skjer på basis av et ELO system som prøver å finne den mest rettferdige matchen den kan finne. Dette vil si at spiller 1 og spiller 2 har en 50/50 sjanse å vinne.

# Deployment
For deploying the server, you need to have a .env file that has a structure of:
```
COUCHDB_URL = couch db url
COUCHDB_USER = couchdb brukernavn
COUCHDB_PASSWORD = couchdb passord

SpillserverURL = match url til spillserver
```
the .env file should be in the root folder
Now you can build a docker image for runing the code. Cd into the application folder and then run:
```
docker build -t matchmaker:v3.1.6 .
```
and then run it with:
```
docker run -d   --name matchmaker-v3.1.6-Battleship -e PORT=9090   --env-file "$PWD/.env"   -v "$PWD/.env:/app/.env:ro"   -p 9090:9090   --restart unless-stopped   matchmaker:v3.1.6
```

Once the docker container has been created, you can check the logs to see if everything works as it should:
```
docker logs -f gameserver_v1
```