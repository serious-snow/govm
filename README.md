# govm

Go 版本管理器：安装多个 Go 工具链，在本机切换默认版本，或使用指定版本运行一条命令。支持 Linux、macOS 和 Windows。

## 快速开始

从 [GitHub Releases](https://github.com/serious-snow/govm/releases) 下载与系统和架构对应的压缩包，按同一版本的 `checksums.txt` 校验后，将 `govm`（Windows 上是 `govm.exe`）放到 `PATH` 中。也可用 Go 1.26 或更新版本从源码构建：

```sh
go install github.com/serious-snow/govm/cmds/govm@main
```

常用工作流（将示例中的版本换成实际需要的版本）：

```sh
govm update
govm list
govm install 1.26
govm list --installed
govm list --installed --json
govm exec 1.26 go test ./...
govm use 1.26
```

`install 1.26` 先刷新官方版本目录，再安装 1.26 系列最新稳定补丁；`install latest` 安装全局最新稳定版。刷新失败会报错，不回退到旧缓存。CI 建议用完整版本号（如 `install 1.26.12`）固定版本。已安装时不重复下载；确需重装请加 `--force`。安装不会自动切换活动版本。

`use 1.26` 和 `exec 1.26 …` 只选择本机已安装的同系列最新稳定版，不联网。显式传完整版本号可以选择特定补丁或预发布版。

`list --installed` 只检查本地工具链，不访问网络。它检查 `bin/go`（Windows 为 `bin/go.exe`）和 `VERSION`，不启动 Go 进程。缺少文件或版本不匹配的目录显示为 `broken`，可以用 `install <version>` 修复。`--json` 可与列表筛选选项组合使用。标准输出只包含 JSON 数组，空列表输出 `[]`，诊断消息写入标准错误。每项包含 `version`、`installed`、`active`、`held` 和 `status`，适用时附带 `problem` 或 `upgradeTo`。

`exec` 只修改子进程的环境，不切换全局版本。它设置 `GOTOOLCHAIN=local`，避免 Go 自动下载并切换到其他工具链。用 `govm setup` 配置 PATH，用 `govm use` 切换默认版本。Windows 创建符号链接需要启用开发人员模式或使用管理员终端。

其他命令：`hold` / `unhold` 保护或解除保护已安装版本；`upgrade` 升级同一 Go 次版本系列的补丁版本；`upgrade govm` 更新通过 GitHub Releases 安装的 govm；`cache dir|size|clear` 管理下载缓存。完整选项见 `govm --help` 或 `govm <command> --help`。

## 项目 Go 版本

在项目根目录运行 `govm init 1.27.3`，并提交生成的 `.govm.yaml`。已有配置时，命令会报错并保留现有文件。

省略版本时，`govm init` 读取当前目录 `go.mod` 的 `go` 指令。`go 1.26` 或 `go 1.26.0` 生成 `go1.26`，`go 1.26.1` 生成固定版本 `go1.26.1`。

```yaml
go: "go1.27.3"
```

每个开发环境运行一次 `govm setup`，并按提示重新打开终端。在项目或子目录里运行 `govm install`，然后照常使用 `go version`、`go test ./...`。govm 从当前目录向上查找最近的 `.govm.yaml`。找不到项目配置时，`go` 使用 `govm use <版本>` 设置的默认版本。

- `go1.27.3` 选择指定版本。`govm install` 会在缺少该版本或安装损坏时安装它。
- `go1.27` 选择本机 1.27 系列最新的可用稳定补丁。`govm install` 只在本机缺少匹配工具链时查询官方最新补丁并安装。
- 显式运行 `govm install 1.27` 会查询官方最新补丁。完整版本也可以直接作为参数传入。

`govm setup` 将代理安装到 `~/.govm/bin`（设置 `GOVM_HOME` 时为该目录下的 `bin`）。如果 shell 需要手动配置，将该目录放到 `PATH` 开头。Windows 上系统 PATH 中的 Go 可能优先于用户 PATH，可以在 PowerShell 当前会话或配置文件中显式调整顺序：

```powershell
$env:Path = "$env:USERPROFILE\.govm\bin;$env:Path"
```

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

示例（目录建议写绝对路径；可省略不需要覆盖的键）：

```yaml
cachePath: /absolute/path/to/cache
installPath: /absolute/path/to/toolchains
```

下载默认使用 SHA-256 校验。`install --ignore-sha256` 会显式跳过校验，不建议日常使用。

## 开发

`.go-version` 固定开发和 CI 的 Go 版本，`.tool-versions` 固定 lint 和发布工具。使用 [mise](https://mise.jdx.dev/) 安装工具：

```sh
mise trust
mise install
mise exec -- make check
mise exec -- make build
make release-check
```

没有 mise 时，可直接运行 `go test ./...` 和 `go build ./cmds/govm`。CI 在三种操作系统上执行测试；推送版本标签触发 GoReleaser。代码边界、维护约定和验证步骤见 [AGENTS.md](AGENTS.md)。
