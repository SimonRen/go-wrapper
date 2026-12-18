# go-wrapper

Give a command a named parent that [Surge Mac](https://manual.nssurge.com/rules/process.html)
can match. For example, `go-us curl` and `go-jp curl` can select different
policies for the same URL.

## Install

On macOS with Go 1.22+ and the Xcode Command Line Tools, run one command
to create the wrappers you want.

```sh
go run github.com/simonren/go-wrapper@latest ai,gpt,ego,sg
```

If you manage Go with mise, you can select the latest stable Go toolchain
for a single invocation.

```sh
mise exec go@latest -- go run github.com/simonren/go-wrapper@latest ai,gpt,ego,sg
```

This writes four independent executables to `~/.local/bin`. Keep that directory
on your `PATH`. To keep the installer as well, use these commands.

```sh
go install github.com/simonren/go-wrapper@latest
go-wrapper us,jp
go-us curl https://example.com
go-jp curl https://example.com
```

Go installs the `go-wrapper` command in `GOBIN`, usually `~/go/bin`.
Use `go-wrapper -dir ~/bin us,jp` to choose another directory for the copies.
Labels can contain lowercase letters, numbers and hyphens. The installer
accepts comma-separated or space-separated labels.

Rerun the same install command to update the selected copies. The installer
leaves other commands alone. It refuses to overwrite unrelated files unless
you pass `-force`, and always refuses symlinks. To uninstall a wrapper,
delete its executable.

## Keep a command in the foreground

Some CLIs delegate work to a shared daemon. When the daemon owns the network
request, Surge may attribute it to that daemon even though the terminal
client was launched by a wrapper. Use the CLI's foreground or standalone
mode when available.

For example, to keep `go-ai claude` out of Claude Code's background
supervisor, put this in `~/.config/go-wrapper/go-ai.json`.

```json
{
  "claude": {
    "CLAUDE_CODE_DISABLE_AGENT_VIEW": "1"
  }
}
```

This turns off [Agent View and background sessions](https://code.claude.com/docs/en/agent-view)
for new launches of `go-ai claude`. Existing sessions keep their original
settings. Other wrappers and commands such as `go-ai curl` are unaffected.

Each wrapper reads its own JSON file. The top-level keys are executable
basenames and the nested keys set environment variables for that command
and its children. If `XDG_CONFIG_HOME` is an absolute path it replaces
`~/.config`. A malformed file stops the wrapper with exit code 125.

## Configure Surge

In Surge Mac 6.13 or later, add rules like these above broader matches in
the active profile. Replace `US-Policy` and `JP-Policy` with your own policy
names.

```ini
[Rule]
AND,((PROCESS-NAME,go-us,include-children),(PROCESS-NAME,curl)),US-Policy
AND,((PROCESS-NAME,go-jp,include-children),(PROCESS-NAME,curl)),JP-Policy
```

Run Surge in rule mode and look for the matching `AND` rule in the request
list. The label has no routing behavior on its own. Surge must capture the
connection and apply a matching rule. The installer never edits your profile.

## How it works

Surge checks the executable filename and the process macOS holds responsible
for a connection. A symlink can resolve to the original filename, so each
wrapper is a real copy. It re-executes itself once to take responsibility
from the terminal, starts the command with the original arguments and
standard streams, and waits for it to exit.

The Go program uses cgo to access private macOS process responsibility
functions. Those functions may change in future macOS releases. macOS can
also ask for separate privacy permissions for a wrapper when it accesses
protected files.

## Development

The project pins Go in `mise.toml`. With mise installed, run
`mise install`, then `mise exec -- go test ./...` and
`mise exec -- go vet ./...`. The tests run locally without Surge.
