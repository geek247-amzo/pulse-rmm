# PulseRMM API

The management API uses `/api/v1`. Its contract is in [openapi-v1.json](../server/static/openapi-v1.json). The older operational API uses `/api` and is described below.

`GET /api/v1/ops-health` requires `audit.read` and reports database status,
last successful backup age, and recent device check-in counts. It never
returns credentials or backup contents. New `/api/v1` keys are scoped; the
legacy Hermes token remains broad and cannot call the new management routes.

## Fleet monitoring

Use `GET /api/v1/fleet-health` with a scoped service key that has `devices.read`. The response counts devices visible to that credential and lists devices needing attention. A device with a stale heartbeat is reported as offline. For online devices the report flags disk and memory readings at or above 90 percent.

```json
{"total_devices":2,"devices_needing_attention":[{"device_id":"example","hostname":"fileserver","last_seen":"2026-11-27T12:00:00Z","reasons":["disk_usage"]}]}
```

## Legacy API authentication

Dashboard login at `POST /api/login` returns a short-lived JWT and an HttpOnly, SameSite=Strict cookie. Dashboard API requests use the bearer JWT. Service clients send `Authorization: Bearer $HERMES_API_TOKEN`. The service token is exchanged internally for a short-lived JWT and currently has administrator-equivalent privileges. There are no per-route scopes today.

All API endpoints except `/api`, `/api/info`, login/logout, and the enrollment-configured binary download require authentication as documented. Use HTTPS; bearer tokens and the session cookie are credentials.

## Example

```sh
export PULSERMM_URL='https://rmm.example.internal'
curl --fail --silent --show-error \
  -H "Authorization: Bearer $HERMES_API_TOKEN" \
  "$PULSERMM_URL/api/devices"
```

## Endpoints

- `GET /api/devices` — current fleet and latest telemetry.
- `GET /api/devices/{device_id}?range=1h|3h|24h|1w|1m` — device details, resource history, jobs, maintenance.
- `GET /api/devices/{device_id}/logs?hours=24&limit=100` — recent endpoint logs.
- `POST /api/devices/{device_id}/analyze` — explicit AI triage request; selected logs/telemetry leave the server for the configured provider.
- `POST /api/v1/actions/ai-approve` — human-only one-click dispatch for the fixed DNS-cache repair (`{"device_id":"…","kind":"flush-dns","consent":true}`). Requires `repairs.request`, `jobs.approve`, `diagnostics.run`, and `jobs.execute`; only the allowlisted Windows/Linux DNS flush can run. AI output cannot supply a command.
- `POST /api/enrollment-token` — authenticated one-time token minting for supported OS/architecture. `DELETE /api/enrollment-token` revokes an unused token. Required by `GET /downloads/get` to retrieve an agent binary.
- `GET /downloads/base?os=linux|windows&arch=amd64` — public, unconfigured base binary for the direct administrator migration installers. It contains no device enrollment token. Existing registrations are read only from the target host by the installer; fresh-device enrollment still requires `/downloads/get` and a one-time token.
- `GET /api/jobs?device_id=...`, `GET /api/audit` — job and audit inspection.
- `POST /api/command` — queue an OS command for an online management agent. Commands are audit logged and run with the agent process's OS permissions. An unanswered queued job is marked failed after two minutes; a late agent result can still replace that timeout with the actual outcome. Telemetry-only agents reject commands.
- `GET|POST /api/alerts`, `GET|POST /api/maintenance` — fleet policies and coordination windows.
- `GET|POST /api/v1/patches?device_id=ID` lists patch jobs, approves a system update (confirm the hostname and supply an optional RFC 3339 time in at), or cancels an undispatched job by ID in cancel.
- `GET|POST|DELETE /api/v1/assistant` reads, extends or clears the current session's read-only assistant conversation. Supply question, page and optional device. No assistant output is executed.
- `POST /api/v1/desktop` validates an enrolled private address and returns a native RDP profile or VNC URI. This records a launch request only.
- `POST /api/v1/screen` pairs two authorized browser sessions for attended, view-only WebRTC sharing.
- `GET|PUT /api/settings`, `GET /api/settings/openai/models` — integration settings and model discovery. OpenAI secrets are write-only and settings are administrator-only; model discovery uses the selected provider.
- `POST /api/settings/codex/login`, `GET /api/settings/codex/status`, `POST /api/settings/codex/logout` — administrator-only ChatGPT/Codex device sign-in, status and disconnect. Provider selection chooses API-key billing or the signed-in account's plan allowance for endpoint triage.

Use endpoint status codes and response bodies as described by OpenAPI. IDs in path segments must be URL encoded by clients.


## Administrator-managed API keys

In Settings → API keys, an administrator can create a named key with a 7, 30, 90, 180, or 365 day expiry (90 days is the default). The plaintext secret is returned once and cannot be retrieved later. Only its SHA-256 hash and a short display prefix are persisted. Keys can be revoked immediately from Settings or via `DELETE /api/admin/api-keys/{id}`.

These keys authenticate to the operational API with administrator-equivalent device access, including command dispatch. They cannot create or revoke other API keys or change platform settings; those management endpoints require the administrator's browser session. The existing `HERMES_API_TOKEN` remains supported for compatibility and keeps its current broad privileges. Store issued keys in a secret manager and transmit them only over HTTPS.

### Request a DNS cache repair

A service key needs both `support.write` and `repairs.request`. Submit
`POST /api/v1/actions` with the enrolled device's ID, kind `flush-dns`,
and `consent: true` after consent has been obtained. The returned action
is pending. A different authorized human operator approves it in Basic
device tasks. After dispatch, read its job ID in `GET /api/v1/jobs` with
`jobs.read` to distinguish successful completion from failure. Windows uses
the DNS client cache and Linux requires resolvectl and systemd-resolved.
The repair runs with the installed endpoint agent's permissions.

### Asset inventory

Fetch a visible device with `GET /api/v1/devices/{device_id}` and read
`device.assets` on the returned row. A missing snapshot means no upgraded
agent has reported inventory yet. The collection timestamp is independent of
the last heartbeat. Category status describes the collection attempt.
Available updates use local package metadata and its freshness depends on
the endpoint's update configuration.

For a fleet export use `GET /api/v1/asset-report.csv` with a scoped
`devices.read` credential. The CSV includes one row per inventory entry,
coverage rows for empty categories, and a row for each device awaiting its
first snapshot. Disk capacity and free space are in bytes on volume rows.
