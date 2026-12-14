# govm

[简体中文](README.md) | **English**

govm is a Go version manager for Linux, macOS, and Windows. It installs multiple Go toolchains, lets you switch the global default, and selects a toolchain when you run `go` in a project.

## Install govm

The quick installers download the latest stable release for your platform, verify its SHA-256 checksum, and install govm in `~/.govm/bin` (or the `bin` directory under `GOVM_HOME` if set). You don't need administrator privileges or an existing Go installation.

### macOS / Linux

```sh
curl -fsSL https://raw.githubusercontent.com/serious-snow/govm/main/scripts/install.sh -o govm-install.sh &&
  sh govm-install.sh &&
  "${GOVM_HOME:-$HOME/.govm}/bin/govm" setup
```

### Windows PowerShell

```powershell
irm https://raw.githubusercontent.com/serious-snow/govm/main/scripts/install.ps1 | iex
$govmRoot = if ($env:GOVM_HOME) { $env:GOVM_HOME } else { Join-Path $env:USERPROFILE '.govm' }
& (Join-Path $govmRoot 'bin\govm.exe') setup
```

If the Go shim isn't active yet, the installer prints a `setup` command you can copy. After running it, open a new terminal and run `govm --version` to verify the installation.

### Install manually

Download the archive for your OS and architecture from [GitHub Releases](https://github.com/serious-snow/govm/releases). Verify it against the `checksums.txt` from the same release, then extract it and put `govm` (or `govm.exe` on Windows) somewhere on your `PATH`.

If you already have Go 1.26.0 or later, you can also install from source:

```sh
go install github.com/serious-snow/govm/cmds/govm@latest
```

When installed from source this way, `govm --version` reports `dev`.

## Quick start

```sh
govm install 1.26
govm use 1.26
govm setup
```

Open a new terminal and run `go version` to verify the selected toolchain. `govm use` sets the global default and, in an interactive terminal, suggests `govm setup` if the shim isn't active. `govm setup` installs the shim and configures your `PATH`; you usually only need to run it once. On Windows, `govm use` needs Developer Mode or an elevated terminal to create the symlink.

## Project Go versions

Run `govm init` in a project root with a valid `go.mod`, then commit the generated `.govm.yaml`. If the configuration file already exists, `govm init` reports an error and leaves it untouched.

```yaml
go: go.mod
```

With `go: go.mod`, the Go shim and `govm install` without a version read the `go` directive from the `go.mod` next to `.govm.yaml` and treat it as the minimum version. For example, `go 1.26.2` prefers the newest installed stable 1.26 patch that is at least 1.26.2. If no installed version in that series qualifies, govm chooses the nearest newer series and its newest installed stable patch.

The Go shim only uses installed toolchains. If no installed version meets the minimum, `govm install` applies the same selection rules to the official version catalog and installs the result. If the `go` directive explicitly requires a prerelease, qualifying prereleases in the same series are also eligible. govm only reads the `go` directive, not `toolchain`. To pin an exact toolchain instead, run `govm init 1.26.12`, which writes `go: "go1.26.12"` to `.govm.yaml`.

For a multi-module workspace, run `govm init go.work` in the directory containing `go.work`. This writes `go: go.work` and applies the same minimum-version rules to the workspace's `go` directive. `govm current` reports `go.work` as the source. govm doesn't discover `go.work` automatically or use the `GOWORK` environment variable to select a toolchain. The Go command itself still follows Go's workspace rules. A closer `.govm.yaml` in a subdirectory takes precedence.

After `govm setup`, run `govm install` from the project or a subdirectory, then use commands such as `go version` and `go test ./...` as usual. The shim searches up from the current directory for the closest `.govm.yaml`. If the configured toolchain is missing, the shim prompts you to run `govm install`. If there is no project configuration, the shim uses the global default set by `govm use <version>`.

With `go -C <directory> ...`, such as `go -C ../app version`, the shim starts its configuration search at the target directory instead of the caller's directory.

- `go1.26.12` pins an exact version. `govm install` installs it if it is missing or broken.
- `go1.26` selects the newest installed stable patch in the 1.26 series. `govm install` fetches and installs the latest official patch only if no matching toolchain is installed.

`govm setup` installs the shim in `~/.govm/bin` (or the `bin` directory under `GOVM_HOME`). On Unix the shim is a symlink to govm; on Windows it is a copy of the govm executable. If you need to configure your shell manually, prepend that directory to your `PATH`. Run `command -v go` (or `(Get-Command go).Source` in PowerShell) to see which executable your shell finds. On Windows, a system Go installation may take precedence over your user `PATH`; you can reorder it in the current PowerShell session or in your profile.

```powershell
$env:Path = "$env:USERPROFILE\.govm\bin;$env:Path"
```

## Command reference

| Command | What it does |
|---|---|
| `govm update`, `govm list` | Refresh or display the official version catalog. `list` prefers the cache. |
| `govm install [version]` | Install a toolchain. Omit the version to use the project configuration, or use `--force` to reinstall. |
| `govm list --installed` | Show installed toolchains and their status without going online. Supports `--json`. |
| `govm list --upgradeable` | Show which installed toolchains have upgrades available. |
| `govm current [--json]` | Show the version, executable path, and selection source for the current directory without going online. |
| `govm doctor` | Diagnose PATH, project configuration, and toolchain installations offline. |
| `govm upgrade --dry-run` | Preview which toolchains would be installed, removed, switched to, or kept. |
| `govm completion <shell>` | Print a shell completion script. |
| `govm use <version>`, `govm unuse` | Set or clear the global default. |
| `govm exec <version> go test ./...` | Run a command with a specific toolchain. Both `exec` and the Go shim set `GOTOOLCHAIN=local` for the child process. |
| `govm hold <version>`, `govm unhold <version>` | Protect an installed version or remove its protection. |
| `govm uninstall <version>` | Uninstall an unprotected version. |
| `govm cache dir`, `govm cache size`, `govm cache clear` | Find the cache directory, check its size, or remove downloaded Go archives. |

An explicit `govm install 1.26` refreshes the official catalog and selects the newest stable 1.26 patch; `govm install latest` selects the newest stable release overall. Either command reports an error if the refresh fails. If the selected toolchain is already installed and healthy, govm reuses it. Use `govm use` to change the default after installation. By contrast, `govm use 1.26` and `govm exec 1.26 …` choose the newest stable patch in that series from installed toolchains. Pin an exact version such as `govm install 1.26.12` for CI, or pass a full prerelease version to install it explicitly.

`govm list --installed` checks `bin/go` (`bin/go.exe` on Windows) and `VERSION`. Installations with missing files or version mismatches are marked `broken`; run `govm install <version>` to repair them. You can combine `--json` with list filters. Standard output contains only a JSON array (`[]` when empty), and diagnostics go to standard error. Each item contains `version`, `installed`, `active`, `held`, and `status`, with `problem` or `upgradeTo` where applicable.

`govm current` uses the same selection rules as the Go shim. Its JSON object contains `version`, `executable`, `source`, and `sourcePath`. The source is `project` for an explicit project version, `go.mod` for a module directive, `go.work` for a workspace directive, or `global` for the global default. `sourcePath` is the corresponding configuration file or global default symlink. If the selected toolchain is unavailable, the command exits nonzero and prints a diagnostic to standard error.

Run `govm --help` or `govm <command> --help` for all options.

## Upgrade Go and govm

```sh
govm update
govm list --upgradeable
govm upgrade --dry-run
govm upgrade
```

`govm upgrade` uses the cached official catalog to install newer patches for each installed Go minor series. If the global default is in scope, it switches to the new patch. It keeps older toolchains by default so projects pinned to them still work. Use `govm upgrade <installed-version>` to upgrade only the specified version.

Once you know no project needs the old toolchains, you can use `--remove-old` to uninstall replaced versions and clear their cached downloads. Versions protected by `hold` are neither upgraded nor uninstalled.

`govm upgrade --dry-run` previews the changes without modifying local state, for example `govm upgrade --dry-run --remove-old 1.27.1`. Both upgrades and previews fail if the catalog cache is missing or corrupt; run `govm update` first to refresh it.

If you installed govm from GitHub Releases, run `govm upgrade govm` to update it. It verifies the download against the new release's `checksums.txt` before replacing the executable. If you installed with `go install`, rerun the source installation command instead.

After a successful self-upgrade, govm prints the old and new versions. In an interactive terminal it also shows a short summary and a link to the release, or just the link if no summary is available. Ordinary commands, CI runs, and Go toolchain upgrades do not show this summary. The old binary runs the upgrade, so if it predates this feature, check [GitHub Releases](https://github.com/serious-snow/govm/releases) for what's new.

`govm upgrade --dry-run govm` reports the latest govm version on GitHub and the archive for your platform.

## Diagnostics and shell completion

Run `govm doctor` to check which Go executable is on `PATH`, which toolchain govm selects, and where its configuration comes from. It also checks for invalid project configuration and broken installations. If the shim is missing or another Go installation comes first on `PATH`, the command suggests a fix and exits nonzero.

Add the relevant command to your shell configuration to enable completion. Version suggestions come from your local installations, for example `govm use 1.27<Tab>`.

| Shell | Enable completion |
|---|---|
| Bash | `source <(govm completion bash)` |
| Zsh | `autoload -Uz compinit && compinit && source <(govm completion zsh)` |
| Fish | `govm completion fish \| source` |
| PowerShell | Run `govm completion pwsh > govm.ps1`, then load the script with `. ./govm.ps1`. |

## Configuration and data

The default root directory is `~/.govm`. Set `GOVM_HOME` to use a different root. govm creates `conf.yaml` the first time a command needs local configuration. Help and version commands do not write local state.

| Purpose | Default path (relative to the root) | Override |
|---|---|---|
| Configuration | `conf.yaml` | `GOVM_HOME` |
| Download cache and version catalog | `.cache/` | `GOVM_CACHE_PATH` takes priority over YAML `cachePath`. |
| Held versions | `state.json` | `GOVM_HOME` |
| Installed toolchains | `.install/<version>/go/` | `GOVM_INSTALL_PATH` takes priority over YAML `installPath`. |
| Global default symlink | `go` | `GOVM_HOME` |
| Go shim | `bin/go` or `bin/go.exe` | `GOVM_HOME` |

The first time govm reads the list of held versions, it checks for legacy `hold.json` files in the current, configured, and default cache directories. If the data agrees, govm imports it into `state.json` and keeps the old files. Related commands report an error if the legacy data conflicts or is corrupt, or if `state.json` uses a newer format. After migration, changing or clearing the download cache does not affect held versions.

Use absolute paths in the configuration and omit any keys you do not need to override:

```yaml
cachePath: /absolute/path/to/cache
installPath: /absolute/path/to/toolchains
```

Downloads are verified with SHA-256 by default. `install --ignore-sha256` explicitly skips that check and is not recommended for normal use.

## Development

`.go-version` pins the Go version for development and CI, and `.tool-versions` pins the lint and release tools. Use [mise](https://mise.jdx.dev/) to install and run them:

```sh
mise trust
mise install
mise exec -- make check
mise exec -- make build
mise exec -- make release-check
```

You can also run `go test ./...` and `go build ./cmds/govm` directly. CI runs tests on Linux, macOS, and Windows. See [AGENTS.md](AGENTS.md) for the architecture, maintenance conventions, and verification steps.

## Releases

Pushing a `v*` tag triggers the GitHub Actions **Release** workflow. GoReleaser builds the platform archives and produces `checksums.txt`. If the workflow did not start for an existing tag, select **Actions → Release → Run workflow** and fill in the `tag` field, or use the GitHub CLI as shown below. See the [release workflow](.github/workflows/release.yml).

To supply custom release notes, add `.github/release-notes/<tag>.md` before publishing. If the file matches the tag, the workflow uses it instead of an automatically generated list of commits. Use the exact heading `## 用户可见变更` (user-visible changes) with up to three short `- ` bullets for the CLI summary. Put additional detail under other headings.

```sh
gh workflow run release.yml --ref main -f tag=v0.0.7
```
