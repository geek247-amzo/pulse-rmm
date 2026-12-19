# Native PulseRMM installation

Choose one server for each independent fleet. Install a monitoring agent on every device you want in that fleet, including the host if you want to monitor it. Separate server installs create independent databases and credentials.

## Server

Each installer contains the web console and five base agent binaries. Run it from a terminal as the intended user. No Docker, Go or Node runtime is needed on the destination. Packages are unsigned development builds.

| Host | Installer in release-dist/native |
| --- | --- |
| Windows x64 | pulsermm-server-windows-amd64.exe |
| Linux x64 | pulsermm-server-linux-amd64 |
| Linux ARM64 | pulsermm-server-linux-arm64 |
| macOS Intel | pulsermm-server-darwin-amd64 |
| macOS Apple silicon | pulsermm-server-darwin-arm64 |

Run the matching commands from the directory containing your installer. Save the generated owner password in a password manager when it appears. A second install refuses to overwrite an existing directory.

### Windows PowerShell

~~~powershell
.\pulsermm-server-windows-amd64.exe install
& "$env:APPDATA\PulseRMM-Server\pulsermm-server.exe" serve
~~~

### Linux

For ARM64 replace amd64 with arm64 in the first two commands.

~~~sh
chmod 700 ./pulsermm-server-linux-amd64
./pulsermm-server-linux-amd64 install
"${XDG_CONFIG_HOME:-$HOME/.config}/PulseRMM-Server/pulsermm-server" serve
~~~

### macOS

For Intel replace arm64 with amd64 in the first two commands. Follow your organization's software approval policy if macOS blocks unsigned software.

~~~sh
chmod 700 ./pulsermm-server-darwin-arm64
./pulsermm-server-darwin-arm64 install
"$HOME/Library/Application Support/PulseRMM-Server/pulsermm-server" serve
~~~

### Operation

Open http://127.0.0.1:8080/ and sign in as owner. The server runs in the foreground. Stop it with Ctrl+C. Run only the serve command to restart it. No operating system service is installed. Keep the entire installation directory private and back it up while stopped, including server.json and data. Remove the directory only if you intend to erase this instance.

The default address accepts local requests only. To serve a LAN, stop the server, set Address in server.json to the host's private IP, select an unused Port (a string), and restrict inbound traffic to the trusted network. Open the dashboard using the reachable hostname or address before generating deployments. Agents use that origin. For protected connections set TLS_CERT_FILE and TLS_KEY_FILE to absolute paths for a trusted certificate and private key and COOKIE_SECURE=true before starting. HTTP exposes enrollment and session credentials to anyone able to observe traffic. Keep secrets out of logs and source control.

## AI providers

In Settings choose a provider, pick a model from the live list and save. Device triage and ticket guidance share that selection. If no API key is configured and an account is signed in, the picker opens on ChatGPT / Codex. Install the Codex CLI on the server before using the account option.

For local inference, start LM Studio's API server on port 1234 or Ollama on port 11434 on the PulseRMM host. Use the default loopback address, load a local chat model, then choose the matching provider and refresh models. The integration calls the provider's OpenAI-compatible model list and chat endpoints without authentication. It does not install a runtime, download model weights or fall back to a cloud provider. A model served through a local provider may itself use remote services, so choose locally hosted weights when processing sensitive data.

## Monitoring agents

In the chosen server's dashboard complete company and site setup. Open Deploy Agent, select the site and target OS/architecture, and run a fresh command on each device under the intended account. Protect each downloaded executable and command as a credential. Confirm the hostname appears under Devices. The standard agent supports management operations as well as monitoring.

- Windows x64 registers the current user's app and starts at sign-in. Remove it through Installed Apps.
- Linux x64 and ARM64 use the current user's systemd manager when available. Check with **systemctl --user status pulsermm-agent** and **journalctl --user -u pulsermm-agent**. For unattended servers the account needs a running user manager after logout, such as administrator-approved lingering. Without a user manager the installer starts the process once and adds desktop autostart for graphical logins.
- macOS Intel and Apple silicon use a LaunchAgent in the current graphical session. Check with **launchctl print gui/$(id -u)/com.pulse.rmm**.

On Unix a different saved enrollment stops the new installer. Confirm the previous enrollment should be replaced before stopping its agent and moving the credential file reported by the installer to a private backup location. Then generate a fresh command. An existing agent does not update itself when the server's download files change.

## Build and verify

From the repository root with Go and Node.js installed, run **node scripts/build-native.mjs**. The build refreshes server/dist and writes server installers and SHA256SUMS to release-dist/native. Use **node tests/native-install.mjs PATH_TO_MATCHING_INSTALLER** to test installation, repeat-install protection, owner login and restart in a temporary profile.
