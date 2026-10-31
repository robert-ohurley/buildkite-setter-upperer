# bksetup

Sets up a Linux, macOS or Windows machine as a Buildkite agent. It installs git, creates a `buildkite-agent` user, downloads the agent from GitHub releases (checksum verified), writes the config and runs the agent as a boot-time service. Re-running it only changes what differs.

## Build

```sh
go build -o bin/bksetup ./cmd/bksetup
GOOS=windows GOARCH=amd64 go build -o bin/bksetup.exe ./cmd/bksetup
GOOS=darwin GOARCH=arm64 go build -o bin/bksetup-darwin ./cmd/bksetup
```

## Install

Linux and macOS, as root:

```sh
export BUILDKITE_AGENT_TOKEN=...
sudo -E bksetup install --queue linux
```

Windows, from an Administrator prompt:

```cmd
set BUILDKITE_AGENT_TOKEN=...
bksetup.exe install --queue windows
```

The token comes from `BUILDKITE_AGENT_TOKEN`, else the first line of stdin (prompted without echo on a terminal). It is never a flag, so it stays out of shell history and process listings. `--dry-run` needs no token.

Install finishes by waiting up to 30s for the agent to register.

| Flag | Default | |
|---|---|---|
| `--queue` | required | Queue tag |
| `--tags` | | Extra tags, `k=v,k=v`. `queue=` isn't allowed here |
| `--name` | `%hostname-%spawn` | Agent name |
| `--spawn` | `1` | Agents run by the one service |
| `--agent-version` | `latest` | Agent version, `X.Y.Z` |
| `--allow-downgrade` | off | Allow replacing the installed agent with an older version |
| `--dry-run` | off | Print what would change, change nothing |

Pass `--agent-version` on every run to stay pinned. Without it a re-run upgrades to the latest release.

## Other commands

```sh
bksetup status              # version, service state, whether the agent registered
bksetup uninstall           # remove the service, binary and config
bksetup uninstall --purge   # also remove builds, plugins and the buildkite-agent user
```

## Where things go

| | Linux | macOS | Windows |
|---|---|---|---|
| Service | systemd `buildkite-agent` | LaunchDaemon `com.buildkite.buildkite-agent` | Windows service `buildkite-agent` |
| Binary | `/usr/local/bin/buildkite-agent` | `/usr/local/bin/buildkite-agent` | `%ProgramFiles%\Buildkite Agent\` |
| Config, hooks | `/etc/buildkite-agent/` | `/etc/buildkite-agent/` | `%ProgramData%\BuildkiteAgent\` |
| Builds, plugins | `/var/lib/buildkite-agent/` | `/Users/buildkite-agent/` | `%ProgramData%\BuildkiteAgent\` |
| Logs | `journalctl -u buildkite-agent` | `/var/log/buildkite-agent.log` | `%ProgramData%\BuildkiteAgent\buildkite-agent.log` |

## Requirements

| OS | |
|---|---|
| Linux | systemd; apt, dnf or apk for git. Fails if the `buildkite-agent` deb/rpm package is installed |
| macOS | Xcode Command Line Tools (`xcode-select --install`). Fails if the Homebrew formula is installed |
| Windows | Windows 10 / Server 2016 or later; winget for git, or install Git for Windows first |

All need outbound HTTPS to `agent.buildkite.com` and `github.com`.

On Windows the service runs a copy of `bksetup.exe` (`service-run`), which starts `buildkite-agent.exe` and sends it Ctrl-Break on stop so running jobs finish, killing it after 2 minutes.
