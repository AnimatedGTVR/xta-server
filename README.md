# XTA Server

Self-hosted identity backend for **Abora LTS**. Single Go binary, SQLite storage, no external database or runtime dependencies required.

XTA (Xeno Tech Accounts) lets IT teams centrally manage machines, users, and policy across a fleet of Abora LTS installs.

---

## How it works

```
Abora LTS machine                      XTA Server
┌─────────────────────┐                ┌──────────────────────┐
│  abora xta enroll   │ ─── HTTPS ──►  │  POST /machines/enroll│
│  abora xta login    │ ─── HTTPS ──►  │  POST /auth/login     │
│  abora xta sync     │ ─── HTTPS ──►  │  GET  /orgs/{id}/users│
│  xta-agent daemon   │ ─── HTTPS ──►  │  GET  /machines/hbeat │
└─────────────────────┘                └──────────────────────┘
```

The server handles:
- **Machine enrollment** — registers machines to an org with a one-time token
- **Authentication** — issues JWTs + refresh tokens for user sessions
- **User sync** — returns org members so `abora xta sync` can write `xta-users.nix`
- **Policy** — per-org or per-machine policy pushed by admins, pulled by machines
- **Heartbeat** — agent daemon pings every N seconds to confirm machine is online

---

## Quick start

### Prerequisites

- Go 1.22+ (`sudo pacman -S go` on Arch, or `nix-shell` in the repo)
- Or use `make nix-run` if you have Nix

### Run locally

```sh
git clone https://github.com/AnimatedGTVR/xta-server
cd xta-server

export XTA_JWT_SECRET="change-me-in-production"
export XTA_ADMIN_TOKEN="your-admin-token"

go run ./cmd/xtaserver
# Listening on :8743
```

### Build a binary

```sh
make build
./xtaserver
```

### Run the smoke test

With the server running in one terminal:

```sh
make smoke ADMIN_TOKEN=your-admin-token
```

This creates a test org, user, and enrollment token in one shot.

---

## Configuration

All config is via environment variables — no config file needed.

| Variable | Default | Description |
|---|---|---|
| `XTA_LISTEN` | `:8743` | Address to listen on |
| `XTA_DB_PATH` | `/var/lib/xta-server/xta.db` | SQLite database path |
| `XTA_JWT_SECRET` | *(random, ephemeral)* | JWT signing secret — **set this or sessions die on restart** |
| `XTA_ADMIN_TOKEN` | *(random, printed at startup)* | Admin API token — **set this** |
| `XTA_TOKEN_TTL` | `8h` | How long JWTs stay valid |
| `XTA_REFRESH_TTL` | `720h` (30d) | How long refresh tokens stay valid |
| `XTA_LOG_REQUESTS` | `true` | Log every request |

---

## API reference

### Public endpoints

```
POST /api/v1/machines/enroll
  Body: { org_id, enroll_token, machine_id, hostname, os }
  → { enrolled, machine_id, org_name }

POST /api/v1/auth/login
  Body: { username, password, machine_id }
  → { token, refresh_token, email, role, expires }

POST /api/v1/auth/refresh
  Body: { refresh_token, machine_id }
  → { token, refresh_token, expires }
```

### Authenticated (Bearer token)

```
GET /api/v1/machines/{machineID}/heartbeat   → 204 No Content
GET /api/v1/machines/{machineID}/policy      → { policy: {...}, revision }
GET /api/v1/orgs/{orgID}/users               → { users: [...] }
```

### Admin (X-Admin-Token header)

```
GET    /api/v1/admin/orgs
POST   /api/v1/admin/orgs
         Body: { name, display_name }

GET    /api/v1/admin/orgs/{orgID}/users
POST   /api/v1/admin/orgs/{orgID}/users
         Body: { username, email, password, role }
DELETE /api/v1/admin/orgs/{orgID}/users/{userID}
PUT    /api/v1/admin/orgs/{orgID}/users/{userID}/role
         Body: { role }

GET    /api/v1/admin/orgs/{orgID}/enrollment-tokens
POST   /api/v1/admin/orgs/{orgID}/enrollment-tokens
         Body: { label, single_use, expires_in_seconds }

PUT    /api/v1/admin/orgs/{orgID}/policy
         Body: { policy: { key: value }, revision }

GET    /api/v1/admin/machines?org={orgID}
PUT    /api/v1/admin/machines/{machineID}/policy
         Body: { policy: { key: value }, revision }
```

---

## Enrolling an Abora LTS machine

**Step 1 — Create an org and enrollment token on the server:**

```sh
# Create org
curl -X POST http://your-server:8743/api/v1/admin/orgs \
  -H "X-Admin-Token: $XTA_ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name":"myorg","display_name":"My Organization"}'

# Create an enrollment token
curl -X POST http://your-server:8743/api/v1/admin/orgs/myorg/enrollment-tokens \
  -H "X-Admin-Token: $XTA_ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"label":"office-machines","single_use":false}'
# → returns { "token": "abc123..." }

# Create a user
curl -X POST http://your-server:8743/api/v1/admin/orgs/myorg/users \
  -H "X-Admin-Token: $XTA_ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"username":"alice","password":"changeme","role":"admin","email":"alice@myorg"}'
```

**Step 2 — Enroll the machine (run on the Abora LTS machine as root):**

```sh
abora xta enroll \
  --server https://your-server:8743 \
  --org myorg \
  --token abc123...

abora xta login    # username: alice, password: changeme
abora xta sync     # pulls users + policy → writes /etc/nixos/xta-users.nix
abora xta status   # verify enrollment, session, and sync state
```

**Step 3 — Apply synced users:**

```sh
sudo nixos-rebuild switch
```

---

## User roles

| Role | Wheel group | Description |
|---|---|---|
| `user` | No | Standard org member |
| `admin` | Yes | Full admin, gets sudo |
| `owner` | Yes | Org owner |
| `it` | Yes | IT/operator access |
| `operator` | Yes | System operator |

---

## Self-hosting with NixOS

A NixOS module is included in `flake.nix`:

```nix
# flake.nix
inputs.xta-server.url = "github:AnimatedGTVR/xta-server";

# configuration.nix
imports = [ inputs.xta-server.nixosModules.xta-server ];

services.xta-server = {
  enable         = true;
  listenAddr     = ":8743";
  dbPath         = "/var/lib/xta-server/xta.db";
  jwtSecretFile  = "/run/secrets/xta-jwt-secret";   # one line: your secret
  adminTokenFile = "/run/secrets/xta-admin-token";  # one line: your token
};
```

The service runs as a dynamic user with `ProtectSystem=strict` and `NoNewPrivileges`.

---

## Production checklist

- [ ] Set `XTA_JWT_SECRET` to a stable random value (losing it logs everyone out)
- [ ] Set `XTA_ADMIN_TOKEN` to a strong secret and keep it out of shell history
- [ ] Put the server behind a reverse proxy (nginx/caddy) with TLS
- [ ] Set `XTA_DB_PATH` to a backed-up location
- [ ] Change default user passwords after creating them

---

## Project structure

```
cmd/xtaserver/        — main entry point
internal/
  api/                — HTTP handlers and router (chi)
    auth.go           — login, token refresh
    machines.go       — enroll, heartbeat, policy fetch
    orgs.go           — org user listing
    admin.go          — admin CRUD endpoints
    middleware.go     — JWT auth, admin token auth, request logger
  config/             — environment variable config loading
  db/                 — SQLite layer (schema, all queries)
  model/              — shared types
  token/              — JWT issue and parse
shell.nix             — nix-shell dev environment (no flakes needed)
flake.nix             — Nix flake + NixOS module for self-hosting
Makefile              — build, run, test, smoke targets
```

---

## License

Part of the Abora LTS project. See the main [Abora-LTS](https://github.com/AnimatedGTVR/Abora-LTS) repo for license details.
