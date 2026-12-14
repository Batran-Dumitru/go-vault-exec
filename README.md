# go-vault-exec

`vault-exec` runs any program with secrets from a [1Claw](https://1claw.co) vault injected into **that program's environment only**. No `.env` file, no `export` in your shell, nothing in `ps` or shell history.

![demo](docs/demo.gif)

```bash
vault-exec --map DB_URL=db/url --map API_TOKEN=api/token -- ./app
```

## Why I built this

_Build log #08._

- **Goal:** Run any program with secrets from 1Claw in its environment only, with no .env file and nothing in my shell, and try a third stack: Go, with 1claw-go-sdk.
- **Snag:** A path outside the agent's scope is refused by the token itself, before any policy runs, so there is no policy.denied event to look for.
- **Fix:** Vault-exec fetches each mapped secret just in time and exits with code 1 before the app starts if any read fails.
- **What I learned:** Fail closed: if one secret is missing, don't start the app half-configured.

## How 1Claw is used

| 1Claw feature | Where | Endpoint / SDK call |
|---|---|---|
| Agent key to short-lived JWT | `agentToken` in `main.go` | `POST /v1/auth/agent-token` |
| Just-in-time secret read, right before the child starts | `run` in `main.go` | `client.Secrets.Get` ([`1claw-go-sdk`](https://github.com/1clawAI/1claw-go-sdk)), `GET /v1/vaults/:id/secrets/*path` |
| Deny by default: an unmapped path is a clear 403 and the child never starts | `explain` in `main.go` | path policy `go-vault-exec/**`, read only |
| Vault auto-pick when the agent sees one vault | `run` in `main.go` | `client.Vaults.List` |
| Short token TTL, agent pinned to one vault | setup below | `agent create --token-ttl 300 --vault-ids` |

## Install and use

Needs Go 1.22+ ([install Go](https://go.dev/doc/install)).

```bash
git clone https://github.com/Batran-Dumitru/go-vault-exec && cd go-vault-exec
go build -o vault-exec .
cp .env.example .env     # put your agent key in it, then: set -a; . ./.env; set +a
./vault-exec --map DB_URL=go-vault-exec/db/url -- sh -c 'echo "DB_URL has ${#DB_URL} chars"'
```

- `--map NAME=path` is repeatable. `NAME` must look like `DB_URL`; `path` is a vault secret path (letters, digits, `. _ -` and `/`; no `..`).
- The child gets your environment, minus `ONECLAW_AGENT_API_KEY`, plus the mapped secrets. The child's exit code is `vault-exec`'s exit code (127 if the command is not found).
- All secrets are fetched before the child starts. If one fails (403 no policy, 404, 402 quota), `vault-exec` prints one line without any value, exits 1 and the child never runs.
- Env: `ONECLAW_AGENT_API_KEY` (required), `ONECLAW_VAULT_ID` (optional), `ONECLAW_AGENT_ID`, `ONECLAW_BASE_URL` (default `https://api.1claw.co`).

## Set up the vault side (once)

```bash
1claw agent create go-vault-exec --token-ttl 300 --vault-ids <vault-id>
1claw policy create -v <vault-id> --principal-type agent --principal-id <agent-id> --path 'go-vault-exec/**' --permissions read
1claw secret set -v <vault-id> go-vault-exec/db/url --stdin
```

`agent create` may also bind the agent to your `default` vault with a broad policy: delete that policy and re-pin with `1claw agent update --vault-ids`. Save the agent key it prints into `.env`.

## Tests

```bash
go vet ./... && go test ./...                          # mocked 1Claw (httptest), no network
set -a; . ./.env; set +a; ONECLAW_SMOKE=1 go test -run Smoke -v   # one live check, a few API calls
```

## Notes on the Go SDK

Used at the `main` branch (`go get github.com/1clawAI/1claw-go-sdk@main`): the latest tag, v0.56.3, does not compile. The SDK's default base URL is `http://localhost:8443`, so `vault-exec` sets `https://api.1claw.co`. `Auth.AgentToken` rejects the live response (`unknown field "agent_id"`), so that single token exchange is plain `net/http`; everything else goes through the SDK. Unix-like systems only are tested.

## License

MIT
