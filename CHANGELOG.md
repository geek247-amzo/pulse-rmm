# Release notes

## Unreleased

### Security

- Update the CI and Docker toolchain to Go 1.27.5 and golang.org/x/net to v0.64.0 to address the HTTP, multipart and JSON advisories reported by govulncheck. The updated modules require Go 1.26.0 or later.

### API and integrations

- Add a searchable management reference, expand both OpenAPI contracts and link Settings to the scoped key creator.
- Provide permission presets, customer selection, explicit global access confirmation and one-time secret display.
- Add the patches.read grant for customer-scoped update reporting. Scheduling and cancelling remain interactive operator actions.

### Support and device management

- Open a dedicated support popup from the Windows tray or the web portal. The tray uses Edge or Chrome app mode when available and falls back to the default browser. The first message creates a ticket. Follow-up notes and AI replies stay in the same thread, even when a technician takes over.
- Request AI troubleshooting with optional device health and a screenshot reviewed by the user. Screen capture requires HTTPS or localhost. Image analysis requires a compatible model.
- Review OS and package updates per device, run them immediately or schedule them without requesting an automatic reboot.
- Save Windows removable-media preferences per device and export a CSV for manual MDM configuration.
- Enable Kids reports per device after guardian permission and user notice. Reports summarize health, network traffic and sampled app observations for up to 30 days. Turning the feature off removes its summaries.

### Console and deployment

- Add guided setup, customer and site selection during enrollment, native builds for Windows, Linux and macOS, and light, dark and system themes.
- Add read-only Ask Pulse with page context, session history, change retrieval and links to review actions. Discover models from Codex, LM Studio or Ollama.
- Add browser-based remote assistance and expand device inventory and performance views.
- Refresh the [screenshot gallery](README.md#screenshots) using synthetic records.


- Add QR-scannable authenticator enrollment under the fleet console Settings page. The QR code is generated locally by PulseRMM and is never sent to a third-party service.
- New agents send a snapshot on connection and report every 60 seconds by default. Add best-effort core frequency, temperature-sensor, boost and thermal-throttle telemetry, and allow a 150-second online grace period.


## 0.2.0 — accounts and support workspace

- Durable account management with global operator and customer-bound roles.
- Authenticator-app MFA, encrypted seeds, one-use recovery codes and persisted/revocable idle-expiring sessions.
- Customer/location/contact directory and explicit device/end-user assignment.
- Support tickets, messages/internal notes, bounded private attachments and in-app notification timeline.
- Consent-based AI advice using the configured OpenAI provider, with a usable human-support fallback.
- Named basic diagnostics with separate operator approval; no shell input in the end-user flow.
- Separate scoped/expiring API credentials with optional customer restrictions; legacy broad keys do not gain access to the new API.
- Support PWA/desktop links and header-only agent credentials in updated binaries; legacy enrolled devices preserved.
- Public source/deployment examples, upgrade/security documentation and CI.

Upgrade requires a complete protected backup and fresh browser login. The initial owner is migrated from existing admin configuration. MFA enrollment/recovery is a local owner action, not automatically completed by deployment. Native tray software, external notification providers and hosted-instance provisioning are not included in this release.
