# govm 维护指南

govm 是 Go 版本管理 CLI，不依赖 AI 服务。此文档面向维护者和编码代理；用户行为和配置以 README 及 CLI 帮助为准。

## 架构边界

| 目录 | 职责 |
|---|---|
| `cmds/govm/` | 进程入口、信号与退出码 |
| `cmd/` | urfave CLI 定义、参数、版本选择、提示与命令编排 |
| `internal/state/` | 本地状态：根目录、版本目录、保留列表、缓存和活动版本查询 |
| `internal/toolchain/` | 获取 Go 目录、安装、激活、启动子进程；不依赖 CLI 或打印用户提示 |
| `config/`、`internal/localfile/` | YAML 默认值和配置持久化、临时文件写入与发布 |
| `pkg/version/`、`pkg/utils/` | 版本比较、下载和压缩包等工具 |

依赖从入口指向 CLI，再指向状态和工具链；不要把 `*cli.Command` 传入底层。状态和流属于一次 CLI 调用，不要引入可变全局变量。网络请求及子进程传递 `context.Context`。平台差异用平台文件隔离。

## 兼容性与验证

- 保留已发布的命令、别名、默认 `~/.govm` 目录结构和 GitHub 资产名。更改数据格式时，先补旧格式读取测试。
- 帮助不创建本地状态；`list --installed` 不联网；`exec` 不修改父进程环境，不在缺少托管 Go 时回退系统 Go。
- 下载默认验证 SHA-256；先在临时目录解压，再发布到安装目录。不要解压归档中的符号链接或路径越界条目。替换活动链接时不得删除同名普通文件或目录。
- 测试使用 `t.TempDir()`、`GOVM_HOME` 和 `httptest`。不要在自动化测试中使用真实用户目录、修改真实 shell 配置或下载公开工具链。
- 提交前执行 `make check`（测试、lint、go.mod 一致性）；涉及平台行为时补 `GOOS=windows GOARCH=amd64 go build ./...`，发布配置改动跑 `make release-check`。报告实际执行的检查与未验证的平台。
