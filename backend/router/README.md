# Router

Every request that comes in gets passed from HAProxy to a router, and the router does three things:

- **Serves the frontend.** The files in `frontend/` are built into the Docker image as `site/`.
- **Checks the login.** Every request needs a valid `sessionToken` cookie, which is looked up in the `sessions` database and remembered for one minute. The only exceptions are the login page, `POST /api/login`, `POST /api/register` and `/healthcheck`. A browser without a valid cookie is sent to `/login/`, and API and WebSocket calls get `401`.
- **Forwards everything else to the correct server.** The router finds the adresses in CouchDB as shown by the table under:

| Path | Goes to                                                                                | Found in |
|---|----------------------------------------------------------------------------------------|---|
| `/api/...` | A logic server. If there is more than one, then they will be chosen using round robin. | `logikk` in `config/servers` |
| `/queue/{game}` (WebSocket) | The matchmaker for the game                                                            | `matchmaker` and `matchmakertype` in `config/servers` |
| `/play/{matchID}` (WebSocket) | The game server that owns the match                                                    | `server` in the match document in `matchlogg` |
| `/healthcheck` | Answered by the router with `ok`                                                       | |
| Everything else | Files in `site/`                                                                       | |

- `config/servers` is read again every 30 seconds. This lets the router register and use a new logic server or matchmaker without restarting.
- Forwarded requests get the header `X-User-ID` with the username of the logged-in user. A header with that name sent by the client is removed first so people can not pretend to be another user.

## Settings

Copy `backend/router/.env.example` to `backend/router/.env` and fill it in. `.env` is not committed since this file holds secrets.

| Variable | Meaning                                                    | Default |
|---|------------------------------------------------------------|---|
| `PORT_FROM_ENV` | Port the router listens on                                 | `8080` |
| `BACKEND_PORT` | Port added to a server address that is written without one | `8080` |
| `COUCHDB_URL` | CouchDB IP-adress, the code adds `http://` and `:5984`.    | Required |
| `COUCHDB_USER` | CouchDB username                                           | Required |
| `COUCHDB_PASSWORD` | CouchDB password                                           | Required |

The router will stop at startup if one of the CouchDB variables is missing, or if CouchDB does not answer within 10 seconds.

## Spin it up with Docker

The commands has to be ran from the **repository root**, not from `backend/router/`. This is because the image needs both `backend/router/` and `frontend/`, and Docker can only copy files that are inside the folder the build is started from.

```sh
docker build -f backend/router/Dockerfile -t router .
docker run -d --name router --env-file backend/router/.env -p 8080:8080 --restart unless-stopped router
docker logs -f router
```

- The log shows `Successfully connected to CouchDB` and `Starting server on port 8080 ...` when the router is up.
- `-p 8080:8080` is `<port on the machine>:<port in the container>`. The second one must be the same as `PORT_FROM_ENV`.
- The frontend is copied into the image when it is built. After a change in `frontend/`, build the image again and replace the container:

```sh
docker build -f backend/router/Dockerfile -t router .
docker rm -f router
docker run -d --name router --env-file backend/router/.env -p 8080:8080 --restart unless-stopped router
```

Check that it answers:

```sh
curl http://localhost:8080/healthcheck    # ok
curl -i http://localhost:8080/            # 401, because curl is not logged in. A browser is sent to /login/
```

## Add the router to haproxy

A new router has to be added to the HAProxy config file. On the load balancer machine:

1. Check that the router answers:

   ```sh
   curl http://<router ip>:<port>/healthcheck    # ok
   ```

2. Open `/etc/haproxy/haproxy.cfg` and add one `server` line for the new router in the backend that lists the routers. The backend name and the addresses below are examples:

   ```
   backend routers
    balance roundrobin
    cookie SERVERID insert indirect nocache secure httponly
    option httpchk GET /healthcheck
    http-check expect status 200
    server router1 192.168.0.115:8080 check cookie router1
    server <name> <IP-adress>:<PORT> check cookie <name>    # <--- the new router
   ```

3. Test the file and reload haproxy. A reload does not cut the connections that are already open:

   ```sh
   sudo haproxy -c -f /etc/haproxy/haproxy.cfg
   sudo systemctl reload haproxy
   ```

Good to know:

- `check` makes haproxy call `/healthcheck` and if a router does not answer it will stop sending traffic to it.
- The queue and the games are WebSockets. To stop these from timing out we set `timeout tunnel` in haproxy to `1h`, so a player waiting in the queue is not cut off by the shorter `timeout client` and `timeout server`.
- Add the IP-address of the new router to `routers` in `config/servers`. This is not used by any other servers currently, but it keeps the overview of the servers complete and would in theory be used when automatically adding/removing the server in HAProxy if we ever got to that stage.
