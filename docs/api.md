# Falcon's API

Everything the panel does goes through its API, so a script or a bot can do it too.

## Get a key

Open **Account**, then **API keys**, and create one. The key is shown once. Treat it like your password.

- A key has the permissions of the account that made it, and never more. For a bot, make an account that may only do what the bot needs.
- **Only look** makes a key that can read, but not change anything.
- A key can end after 30 days, 90 days or a year, or have no end. Delete it on the same page.
- With two-step login on, a key also works as the password for SFTP. A key that only looks can only read there.

Send it with every request:

```bash
curl -H "Authorization: Bearer YOUR_KEY" https://panel.example.com/api/servers
```

Without HTTPS the key travels unencrypted, just like a password.

## How it answers

Requests and answers are JSON. A request with a body needs `Content-Type: application/json`. Success is `200`, `201` or `202` with a body, or `204` without one. A mistake looks like this:

```json
{ "error": "wrong_state", "detail": "stopping" }
```

`error` is a fixed name that a program can rely on; `detail` is only there when it helps. Common ones:

| Status | `error` | Meaning |
|---|---|---|
| 401 | `wrong_key` | The key is wrong, deleted or expired |
| 403 | `read_only_key` | This key may only look |
| 403 | `not_with_key` | Only possible in a browser, such as changing a password |
| 403 | `forbidden` | The account may not do this |
| 404 | `not_found` | It does not exist, or the account may not see it |
| 409 | `wrong_state` | Not possible in the server's current state |
| 409 | `moving` | The server is on its way to another machine |

Times are milliseconds since 1970. Sizes are bytes, unless the name ends in `_mb`.

## What people use most

`ID` is the server's `id` from `GET /api/servers`.

| Request | What it does |
|---|---|
| `GET /api/servers` | Every server the account may see, with its state, players, CPU and RAM |
| `GET /api/servers/ID` | One server |
| `POST /api/servers/ID/power` | `{"action": "start"}`, or `stop`, `restart`, `kill` |
| `POST /api/servers/ID/command` | `{"command": "say Hello"}` |
| `GET /api/servers/ID/players` | Who is playing |
| `GET /api/servers/ID/backups` | The list of backups |
| `POST /api/servers/ID/backups` | Makes a backup. It runs on after the answer |
| `GET /api/servers/ID/backups/BACKUP` | Downloads one as a zip |
| `POST /api/servers/ID/backups/BACKUP/restore` | Restores one. The server has to be off |
| `GET /api/servers/ID/files?path=plugins` | What is in a folder |
| `GET /api/servers/ID/file?path=server.properties` | Downloads a file |
| `PATCH /api/servers/ID` | Changes settings, such as `{"memory_mb": 4096}` |
| `GET /api/software/KIND/versions` | Versions of `paper`, `fabric` and so on |
| `GET /api/software/KIND/versions/VERSION/loaders` | Versions of the mod loader, for `fabric`, `forge` and `neoforge` |
| `GET /api/update` | Whether a newer Falcon has been published, for admins |
| `GET /api/activity` | What was done, for admins |

`status.state` is one of `offline`, `starting`, `running`, `stopping`, `crashed`, `installing`, `install_failed`, `restoring` or `asleep`. `status.tick` has the `tps` and `mspt`, but only while somebody has the server's page open.

For example, a restart with a warning:

```bash
API=https://panel.example.com/api/servers/ID
AUTH="Authorization: Bearer YOUR_KEY"
curl -H "$AUTH" -H "Content-Type: application/json" -d '{"command":"say Restarting in 30 seconds"}' $API/command
sleep 30
curl -H "$AUTH" -H "Content-Type: application/json" -d '{"action":"restart"}' $API/power
```

The panel's own pages use nothing else, so the browser's network tools show the request behind any button. The complete list is in [`internal/panel/panel.go`](../internal/panel/panel.go). Requests that are not in the table above may change between versions.

## Messages from Falcon

To hear about a crash without asking again and again, use **Alerts** in the server's settings. Falcon sends JSON to your address:

| Field | |
|---|---|
| `event` | `crash`, `up`, `down`, `lost` (its machine cannot be reached), `schedule` (one failed) or `test` |
| `server` | The server's name |
| `text` | A sentence for people |
| `reason`, `detail` | Why, if Falcon knows |
| `restarting` | Whether Falcon starts it again |
| `at` | When |
