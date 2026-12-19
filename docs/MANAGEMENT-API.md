# Management API v1

Base URL: `https://YOUR_DOMAIN/api/v1`. Use normal hostname/certificate validation. No redirect or insecure TLS workaround is part of onboarding.

## Authentication

Create one named key per external agent/profile at `/manage.html#keys` -> Agent API keys. Send `Authorization: Bearer $PULSERMM_API_KEY`. Keys are shown once, hash-stored, expire in 1–365 days and revoke immediately. Explicit scopes are required; optional customer IDs restrict object access. An empty customer restriction deliberately grants the selected scopes across all customers. Service keys cannot manage human accounts or issue/revoke keys.

First verify `GET /status` and compare the returned identity/scopes with the intended profile. Presence of an environment variable is not proof of identity. Never fall back to a different profile's or a shared token. Keys issued through the old `/api/admin/api-keys` UI remain legacy broad credentials; new issuance there is disabled. They do not gain access to this expanded API.

```sh
curl --fail --silent --show-error \
  -H "Authorization: Bearer $PULSERMM_API_KEY" \
  https://YOUR_DOMAIN/api/v1/status
```

Human sessions use `/api/login` with JSON `username`, `password`, and `otp` when enrolled. Responses include a session cookie and bearer token for the legacy console. Cookie-based mutations require `X-Pulse-CSRF: 1`. Session/credential secrets never appear in resource views. `/api/logout` revokes the current session. Login attempts are throttled.

## Integration setup and examples

Use the searchable reference at `/api-reference.html`. It reads the same [OpenAPI contract](../server/static/openapi-v1.json) as the key creator. Choose **Service key compatible** to exclude interactive routes. In Settings, choose **Manage API keys**, pick a customer and start with a preset. Customize the grants before issuing. The API accepts multiple IDs in `customers`. The page offers one customer or explicitly confirmed global access.

| Preset | Initial grants |
| --- | --- |
| Fleet monitoring | `devices.read`, `patches.read` |
| Update reporting | `patches.read` |
| Support desk | `devices.read`, `support.read`, `support.write`, `messages.send` |
| Audit and operations | `audit.read` |
| Custom | None until selected |

Only an owner or administrator can issue a key. Example request body for `POST /api/v1/keys` using an authenticated session and CSRF header follows.

```json
{"name":"Update dashboard","days":30,"customers":["CUSTOMER_ID"],"scopes":["patches.read"]}
```

The 201 response contains `key` once and a `record` with metadata. `created` and `expires` are Unix seconds. To rotate, create a replacement, verify its identity and access from the client, switch over, then delete the previous key by ID. A 401 means authentication failed. A 403 means the grant or role is insufficient. A 404 can indicate an out-of-scope target. On a 409, reload state before deciding whether to retry.

Set `PULSERMM_URL` to your HTTPS origin without a trailing slash. Supply the key through your secret manager. For an update reporting key use a device ID already known to the integration.

```sh
curl --fail --silent --show-error \
  -H "Authorization: Bearer $PULSERMM_API_KEY" \
  "$PULSERMM_URL/api/v1/patches?device_id=$DEVICE_ID"
```

The response contains `device_id`, `source`, `blocked`, `jobs` and, when inventory is present, `available_package_updates`. Each job summary has an ID, status, due time and creation and completion timestamps. Unfinished jobs may have zero timestamps. Job output, approver names and credentials are excluded from this projection. Other grants such as `jobs.read` independently permit broader views.

For a support integration with `support.write`, create a ticket as follows. A customer-bound credential should specify its permitted customer or an assigned device.

```sh
curl --fail --silent --show-error \
  -H "Authorization: Bearer $PULSERMM_API_KEY" -H 'Content-Type: application/json' \
  --data '{"customer_id":"CUSTOMER_ID","subject":"Printer offline","body":"The office printer stopped responding.","priority":"normal"}' \
  "$PULSERMM_URL/api/v1/tickets"
```

Use the returned ID for `POST /tickets/{id}/messages` with `{"body":"Checked the network connection","internal":false}`. Replies require both `support.write` and `messages.send`. The support popup uses the same ticket, message and assistance endpoints. Saving a ticket and requesting AI advice are separate operations.

## Interactive workflows

Paths below are relative to `/api/v1`. Service keys cannot perform the interactive actions. Use a signed-in session and send `X-Pulse-CSRF: 1` on cookie-authenticated mutations.

| Endpoint | Access and behavior |
| --- | --- |
| GET /setup, POST /setup | Check setup state. Only the owner can initialize company, timezone and sites. |
| GET, POST, DELETE /assistant | Users with device read access can read session turns, ask with `{"page":"inventory","device":"DEVICE_ID","question":"What needs attention?"}` or clear the chat. The assistant can recommend review links. It cannot dispatch changes. |
| GET /patches?device_id=ID | Operators see job records. Service keys with `patches.read` receive the restricted summary above. |
| POST /patches?device_id=ID | Operator only. Use `{"confirm":"HOSTNAME"}` for immediate dispatch. Add an RFC 3339 `at` time up to 90 days ahead or use `{"cancel":"JOB_ID"}` for a pending schedule. No automatic reboot. |
| GET, PUT /device-policy?device_id=ID | Owner or administrator. Fetch the revision before saving. Example body `{"revision":0,"disk":"write","optical":"block","kids":false,"consent":false}`. Empty media values leave the device unmanaged. Windows enforcement requires a separate manual step. |
| GET /family-notice | Signed-in user. Lists visible devices with reporting enabled. |
| GET /family-reports?days=7&device_id=ID | Owner or administrator. Choose 1, 7 or 30 UTC days. Device ID is optional. Counts show process observations including background apps. Obtain permission and give notice before enabling with kids and consent set to true. Disabling deletes summaries. |
| POST /screen | Attended view-only screen sharing. An operator creates a short-lived pairing code. The participant previews and approves sharing. Use offer, poll, answer and stop for signaling. |
| POST /desktop | Operators can prepare an RDP profile or VNC link with device, address and protocol. The address must belong to the device. The endpoint does not supply credentials. |

Access to Ask Pulse history ends with the session. Operational change indexing and inventory retrieval are internal. The API does not expose a training or vector database administration endpoint. Theme selection is a browser preference.

## Resource routes

| Route | Methods | Purpose |
|---|---|---|
| `/status` | GET | Identity, role and configured scope names |
| `/audit` | GET | Scoped audit history, latest first; optional limit 1–1000 |
| `/diagnostics` | GET | Available named diagnostics and approval requirement |
| `/users` | GET, POST | Human administrator account list/create |
| `/users/{id}` | PUT | Human administrator account edit/disable/password reset; owner protections apply |
| `/keys` | GET, POST | Human administrator scoped key list/create |
| `/keys/{id}` | DELETE | Human administrator key revocation |
| `/customers` | GET, POST | Customer list/create |
| `/customers/{id}` | GET, PUT | Customer view/edit/archive |
| `/locations` | GET, POST | Customer-linked locations |
| `/locations/{id}` | GET, PUT | Location view/edit/archive |
| `/contacts` | GET, POST | Customer-linked people and communication preferences |
| `/contacts/{id}` | GET, PUT | Contact view/edit/archive |
| `/devices` or `/devices/{id}` | GET | Visible device telemetry plus assignment; collection-shaped JSON |
| `/assignments` | GET | Visible assignments |
| `/assignments/{device_id}` | PUT | Customer/location/contact/portal-user assignment |
| `/tickets` | GET, POST | Visible requests/list/create |
| `/tickets/{id}` | GET, PUT | Read/update request status/assignee |
| `/tickets/{id}/messages` | POST | Visible reply or authorized technician internal note |
| `/tickets/{id}/files` | GET, POST | Private attachment list/upload |
| `/tickets/{id}/files/{file_id}` | GET | Authorized attachment download |
| `/tickets/{id}/assist` | POST | Explicit consent-based AI advice; no command execution |
| `/actions` | GET, POST | Consent-based allowlisted diagnostic requests |
| `/actions/{id}/approve` | POST | Different authorized operator approves and dispatches once |
| `/actions/ai-approve` | POST | Human operator explicitly dispatches the fixed AI-recommended DNS cache repair |
| `/jobs` | GET | Visible job results; end users see only diagnostics requested by them |
| `/notifications` | GET | Current user's in-app support updates |

Collections are JSON arrays. GET-with-id directory/ticket/device views retain array shape; an inaccessible directory/ticket has no visible entries, while a device returns 404. Do not infer an inaccessible object's existence from an empty result. Collection pagination, signed outbound webhooks and external email/SMS providers are future work; use bounded deployment/fleet sizes meanwhile.

## Payloads

Customer/location/contact records accept: `name`, `customer_id`, `location_id`, `email`, `phone`, `address`, `timezone`, `preferred_channel`, `communication_methods`, `notification_consent`, `active`. Locations require an active customer; contact locations must be in the same customer. Contact methods: `in_app`, `email`, `phone`, `sms`, `whatsapp`. Actual external sending adapters are not enabled. Referenced device assignments must be changed before a related record can be archived.

Users: `username`, `email`, `role`, `customer_id`, `active`, `password`. Roles: `owner`, `admin`, `technician` (global); `customer_admin`, `viewer`, `end_user` (require a customer). Create passwords are required, 14–72 characters; edit can leave password blank to retain it. Account edits revoke that user's sessions. Owners cannot disable/demote/rename themselves through the management endpoint. Administrators cannot change owner accounts. Password reset does not reset an enrolled second factor.

Scoped keys: `name`, `scopes` (nonempty array), `customers` (array, empty = all), `days` (1–365). The plaintext `key` appears only in the successful create response; subsequent views contain a short prefix and metadata. Do not automatically repeat an uncertain key-creation POST; inspect the key list and revoke/reissue if needed.

Assignments: `customer_id`, `location_id`, `contact_id`, `user_id`; the path identifies the enrolled device. Account/contact/location must match the assigned customer. Only global operators can initially claim unassigned devices.

Tickets: `subject`, `body`, `device_id`, `customer_id`, `priority` (`low|normal|high|urgent`). Device assignment determines customer where present. Updates: `status` (`open|in_progress|waiting_on_user|resolved|closed`), `assignee` (active global operator account ID). Messages: `body`, `internal` (boolean). Internal notes are not returned to customer users.

Files: multipart fields `file` and `consent=true`; max 2 MiB, five files per request. Accepted types: PNG, JPEG, WebP, PDF, plain UTF-8 text. Downloads use attachment disposition and are not executed/previewed. There is no antivirus scanning service; never open untrusted attachments casually. Attachments are never automatically sent to AI.

AI assistance accepts `{"consent":true}` and sends up to eight recent visible messages to the configured AI provider. A signed-in requester may add `share_health:true` for an accessible device. To include a reviewed image, set `share_image:true` and pass `screenshot` as a JPEG data URL with at most 900,000 base64 characters and 1920 pixels per side. The image is separate from ticket attachments. The response becomes a public ticket reply. Three requests per minute per caller. A 502 or 503 leaves the existing ticket available for human follow-up.

Diagnostic request: `device_id`, `kind` (`system-info|storage-check|network-check`), `consent=true`. A different authorized operator needs `jobs.approve`, `jobs.execute` and `diagnostics.run` to dispatch. Requests expire after 24 hours; a processed request cannot be replayed. Commands are fixed server-side and never accept arbitrary shell input. New agents impose a 60-second timeout and bounded output. A delivery-uncertain request is not automatically retried: reconcile the associated job first.

AI repair dispatch: `POST /actions/ai-approve` accepts only `{"device_id":"…","kind":"flush-dns","consent":true}`. A human owner, administrator, or technician must hold `repairs.request`, `jobs.approve`, `diagnostics.run`, and `jobs.execute`. The endpoint accepts no command text, supports Windows/Linux only, and records an audit event.

## Account self-service routes (outside v1)

- `GET /api/account/me`, `GET /api/account/sessions`.
- `POST /api/account/mfa/setup`: current `password`; returns enrollment secret/URI only to that authenticated account.
- `POST /api/account/mfa/confirm`: current `password`, current `otp`; returns recovery codes once.
- `POST /api/account/mfa/disable`: current `password` plus authenticator/recovery `otp`.
- `POST /api/account/password`: current `password`, `new_password`, and `otp` when MFA is enabled; invalidates all sessions.
- `POST /api/account/logout-all`: current `password` and `otp` when enabled.

Codes are time-based six-digit TOTP with 30-second intervals. A successfully used time step cannot be replayed; wait for a new code before another protected action. Recovery codes are one-use and must be stored privately. No API key can enroll/reset a human factor.

## Authority and retries

A valid key is not owner authority to perform an action. Read current target state and live grants first. GET is read-only; do not blindly retry uncertain mutations, sends or dispatches. Every changed device/request/user is checked against the caller's role and customer/device restrictions. New unknown scopes are rejected. Existing legacy fleet commands remain powerful and are for separately authorized global operators only.

See `/openapi-v1.json` for the machine-readable route contract. OpenAPI specifies the route/method/security surface; the payload fields and rollout limits above remain part of the contract.

Customer ownership is stable in this release: devices, contacts and locations cannot silently move to another customer and carry historical information along. Create a separate directory record for another customer; cross-customer device transfers need a reviewed decommission/migration workflow outside this version. Within-customer location/contact/user reassignment is supported. Restricted customer keys with customers.write may update their bound customer records, but cannot create unrelated customers.

GET /actions accepts jobs.read or diagnostics.read. GET /audit requires audit.read; customer-restricted keys receive their own actor events and device events within their permitted customers. Customer-bound human roles do not receive global audit access.
