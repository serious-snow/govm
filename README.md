# govm

**简体中文** | [English](README.en.md)

govm 是 Go 版本管理器，可以安装多个 Go 工具链、切换本机默认版本，并让 `go` 按项目选择版本。支持 Linux、macOS 和 Windows。

## 安装 govm

快捷安装会下载对应平台的最新稳定发布包，验证 SHA-256 后将 govm 安装到 `~/.govm/bin`（设置了 `GOVM_HOME` 时使用该目录下的 `bin`）。安装只需要当前用户权限，机器上可以没有 Go。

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

如果 Go 代理尚未生效，安装脚本会输出一条可复制的 `setup` 命令。运行 `setup` 后重新打开终端，再用 `govm --version` 确认安装。

### 手动安装

下载系统和架构对应的压缩包，用同一版本的 `checksums.txt` 校验 SHA-256，解压后将 `govm`（Windows 上是 `govm.exe`）放到 `PATH` 中。[GitHub Releases](https://github.com/serious-snow/govm/releases)

如果已有 Go 1.26.0 或更新版本，也可以从源码安装。

```sh
go install github.com/serious-snow/govm/cmds/govm@latest
```

源码安装生成的二进制会在 `govm --version` 中显示 `dev`。

## 快速开始

```sh
govm install 1.26
govm use 1.26
govm setup
```

重新打开终端后，运行 `go version` 确认版本。`govm use` 设置全局默认版本，在交互终端里检测到 Go 代理尚未生效时会提示运行 `govm setup`。`govm setup` 安装 Go 代理并配置 PATH，通常只需执行一次。Windows 上 `govm use` 创建符号链接需要开启开发人员模式，或在管理员终端运行。

## 项目 Go 版本

在包含有效 `go.mod` 的项目根目录运行 `govm init`，并提交生成的 `.govm.yaml`。已有配置时，命令会报错并保留现有文件。

```yaml
go: go.mod
```

使用 `go: go.mod` 时，Go 代理和无参数的 `govm install` 会读取与 `.govm.yaml` 同目录的 `go.mod`，把其中的 `go` 指令作为最低版本。例如 `go 1.26.2` 会优先使用本机 1.26 系列中不低于 1.26.2 的最新稳定补丁。本机同系列没有可用版本时，会选择最近的更高系列及其最新稳定补丁。

Go 代理只查找本机工具链。无参数的 `govm install` 在本机没有可用版本时，会按同一规则从官方目录选版安装。`go` 指令明确要求预发布版本时，同系列中满足要求的预发布版本也可参与选择。govm 只读取 `go` 指令。项目可以运行 `govm init 1.26.12`，在 `.govm.yaml` 中写入 `go: "go1.26.12"` 来固定工具链。

多模块工作区可以在 `go.work` 所在目录运行 `govm init go.work`，生成 `go: go.work` 的配置。它用同目录 `go.work` 的 `go` 指令作为工作区的最低版本，沿用上述选版规则；`govm current` 会显示来源为 `go.work`。govm 不会自动发现 `go.work`，也不用 `GOWORK` 环境变量改写选版来源；实际运行的 Go 命令仍按 Go 自己的规则处理工作区。子目录中更近的 `.govm.yaml` 仍然优先。

完成 `govm setup` 后，在项目或子目录中运行 `govm install`，然后照常使用 `go version`、`go test ./...`。Go 代理从当前目录向上查找最近的 `.govm.yaml`。缺少项目指定的工具链时，它会提示运行 `govm install`。找不到项目配置时，`go` 使用 `govm use <版本>` 设置的默认版本。

如果使用 `go -C <目录> ...`（例如 `go -C ../app version`），Go 代理会从指定目录查找项目配置，而不是从调用目录查找。

- `go1.26.12` 固定到指定版本。`govm install` 会在缺少该版本或安装损坏时安装它。
- `go1.26` 选择本机 1.26 系列最新的可用稳定补丁。`govm install` 只在本机缺少匹配工具链时查询官方最新补丁并安装。

`govm setup` 将代理安装到 `~/.govm/bin`（设置 `GOVM_HOME` 时为该目录下的 `bin`）。Unix 上代理是指向 govm 的符号链接，Windows 上是 govm 的可执行文件副本。如果 shell 需要手动配置，将该目录放到 PATH 开头。可用 `command -v go`（PowerShell 中用 `(Get-Command go).Source`）检查实际命中的路径。Windows 上系统 PATH 中的 Go 可能优先于用户 PATH，可以在 PowerShell 当前会话或配置文件中显式调整顺序。

```powershell
$env:Path = "$env:USERPROFILE\.govm\bin;$env:Path"
```

## 命令速查

| 命令 | 用途 |
|---|---|
| `govm update`、`govm list` | 刷新和查看官方版本目录。`list` 优先读取缓存的版本目录 |
| `govm install [版本]` | 安装工具链。省略版本时读取项目配置，`--force` 可重装 |
| `govm list --installed` | 离线查看本机版本和安装状态，可加 `--json` |
| `govm list --upgradeable` | 查看有哪些已安装版本可升级 |
| `govm current [--json]` | 离线查看当前目录选中的 Go 版本、可执行文件路径和选择来源 |
| `govm doctor` | 离线诊断 PATH、项目配置和工具链安装 |
| `govm upgrade --dry-run` | 预览升级会安装、卸载、切换或保留的版本 |
| `govm completion <shell>` | 输出 Shell 补全脚本 |
| `govm use <版本>`、`govm unuse` | 设置或清除全局默认版本 |
| `govm exec <版本> go test ./...` | 用指定工具链运行一条命令。`exec` 和 Go 代理都为子进程设置 `GOTOOLCHAIN=local` |
| `govm hold <版本>`、`govm unhold <版本>` | 保护或解除保护已安装版本 |
| `govm uninstall <版本>` | 卸载未被保护的版本 |
| `govm cache dir`、`govm cache size`、`govm cache clear` | 查看缓存目录，统计或清理 Go 下载归档 |

显式运行 `govm install 1.26` 会刷新官方目录并选择 1.26 系列最新稳定补丁，`govm install latest` 选择官方最新稳定版。刷新失败会报错。已有健康安装时会复用该版本，安装完成后可用 `govm use` 切换默认版本。`govm use 1.26` 和 `govm exec 1.26 …` 从本机选择同系列最新稳定版。CI 可以用完整版本号（例如 `govm install 1.26.12`）固定工具链，完整版本号也可用于选定预发布版本。

`govm list --installed` 检查 `bin/go`（Windows 为 `bin/go.exe`）和 `VERSION`。缺少文件或版本不匹配的目录显示为 `broken`，可以用 `govm install <版本>` 修复。`--json` 可与列表筛选选项组合使用。标准输出只包含 JSON 数组，空列表输出 `[]`，诊断消息写入标准错误。每项包含 `version`、`installed`、`active`、`held` 和 `status`，适用时附带 `problem` 或 `upgradeTo`。

`govm current` 使用与 Go 代理相同的选择规则。`--json` 输出一个对象，包含 `version`、`executable`、`source` 和 `sourcePath`。`source` 为 `project`（项目直接指定版本）、`go.mod`（跟随模块的 `go` 指令）、`go.work`（跟随工作区的 `go` 指令）或 `global`（全局默认版本），`sourcePath` 是对应的配置文件或默认版本符号链接。如果选中的工具链不可用，命令返回非零退出码并在标准错误给出提示。

完整选项见 `govm --help` 或 `govm <命令> --help`。

## 升级 Go 和 govm

```sh
govm update
govm list --upgradeable
govm upgrade --dry-run
govm upgrade
```

`govm upgrade` 根据缓存的官方版本目录安装各 Go 次版本系列的新补丁；如果全局默认版本在本次升级范围内，也会切换到新补丁。默认保留旧工具链，让固定到旧版本的项目继续可用。可以用 `govm upgrade <已安装版本>` 只升级指定版本。

如果确认没有项目需要旧工具链，可以加 `--remove-old`，卸载被替换的版本并清理对应的下载缓存；`hold` 保护的版本仍不会升级或卸载。

`govm upgrade --dry-run` 预览操作而不修改本地状态，例如 `govm upgrade --dry-run --remove-old 1.27.1`。缓存缺失或损坏时，升级和预览均会报错；先运行 `govm update` 刷新缓存。

通过 GitHub Releases 安装的 govm 可运行 `govm upgrade govm` 自升级。它会用新发布包的 `checksums.txt` 校验下载，再替换本机可执行文件。用 `go install` 安装的构建可以重新运行上面的源码安装命令更新。

自升级成功后会显示升级前后的版本。交互式终端还会显示目标版本的简短变更摘要和 Release 链接；没有摘要时只显示链接。普通命令、CI 和 Go 工具链升级不会显示这份摘要。运行自升级命令的旧版 govm 如果尚不支持此功能，本次升级不会显示摘要，可直接查看 [GitHub Releases](https://github.com/serious-snow/govm/releases)。

`govm upgrade --dry-run govm` 查询 GitHub 上最新的 govm 版本和对应平台的安装包名称。

## 诊断与 Shell 补全

运行 `govm doctor` 查看 PATH 查到的 Go 路径、govm 选中的工具链和配置来源。它也会检查项目配置和损坏的安装。代理缺失或排在另一份 Go 后面时，诊断会给出相应的处理提示并返回非零退出码。

将对应命令加入 Shell 配置文件可自动启用补全。版本建议来自本机，例如 `govm use 1.27<Tab>`。

| Shell | 启用命令 |
|---|---|
| Bash | `source <(govm completion bash)` |
| Zsh | `autoload -Uz compinit && compinit && source <(govm completion zsh)` |
| Fish | `govm completion fish \| source` |
| PowerShell | `govm completion pwsh > govm.ps1`，然后用 `. ./govm.ps1` 加载脚本 |

## 配置与数据

默认根目录为 `~/.govm`，可用 `GOVM_HOME` 指定独立目录。首次执行需要本地配置的命令时创建 `conf.yaml`。帮助和版本输出不会写入状态。

| 用途 | 默认位置（相对于根目录） | 覆盖方式 |
|---|---|---|
| 配置 | `conf.yaml` | `GOVM_HOME` |
| 下载缓存、可用版本目录 | `.cache/` | `GOVM_CACHE_PATH` 优先，其次是 YAML 的 `cachePath` |
| 保留列表 | `state.json` | `GOVM_HOME` |
| 已安装工具链 | `.install/<version>/go/` | `GOVM_INSTALL_PATH` 优先，其次是 YAML 的 `installPath` |
| 活动版本链接 | `go` | `GOVM_HOME` |
| Go 代理 | `bin/go` 或 `bin/go.exe` | `GOVM_HOME` |

首次读取保留列表时，govm 会检查当前缓存目录、配置中的缓存目录和默认缓存目录里的旧 `hold.json`。找到的数据一致时自动导入 `state.json`，保留旧文件。旧数据冲突、损坏，或 `state.json` 由更高版本的格式写入时，相关命令会报错。迁移后更改缓存目录或清除下载缓存不会影响保留列表。

配置示例使用绝对路径，可以省略不需要覆盖的键。

```yaml
cachePath: /absolute/path/to/cache
installPath: /absolute/path/to/toolchains
```

下载默认使用 SHA-256 校验。`install --ignore-sha256` 会显式跳过校验，不建议日常使用。

## 开发

`.go-version` 固定开发和 CI 的 Go 版本，`.tool-versions` 固定 lint 和发布工具。以下命令使用 [mise](https://mise.jdx.dev/) 安装和运行工具。

```sh
mise trust
mise install
mise exec -- make check
mise exec -- make build
mise exec -- make release-check
```

也可以直接运行 `go test ./...` 和 `go build ./cmds/govm`。CI 在 Linux、macOS 和 Windows 上执行测试。代码边界、维护约定和验证步骤见 [AGENTS.md](AGENTS.md)。

## 发布

推送 `v*` 版本标签会触发 GitHub Actions 的 **Release** 工作流，由 GoReleaser 构建平台归档并生成 `checksums.txt`。如果标签已推送但工作流没有启动，可以在 **Actions → Release → Run workflow** 的 `tag` 字段填入已有标签，也可以用 GitHub CLI 手动触发。[发布工作流](.github/workflows/release.yml)

发版前可以在 `.github/release-notes/<标签>.md` 编写发布说明。存在与标签匹配的文件时，工作流使用它代替自动生成的提交列表。在 `## 用户可见变更` 下用 `- ` 列出最多三条简短变化供 CLI 展示；补充细节可写在其他小节。

```sh
gh workflow run release.yml --ref main -f tag=v0.0.7
```
