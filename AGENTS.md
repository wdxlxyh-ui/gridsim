# AGENTS.md：给 AI 助手的项目规则

本文件写给所有在本仓库工作的 AI 助手（Kiro、Claude、Codex、Cursor 等）。动手前先读完。架构与代码位置见 `.kiro/steering/codebase-architecture.md` 和 `.kiro/steering/quick-reference.md`。

## 1. 发行与部署：只有一条路

| 步骤 | 命令 | 产物 |
|---|---|---|
| 构建发行包 | `bash release.sh`（`make dist` 等同） | `dist/gridsim-install-v<版本>-linux-amd64.sh`、`...-linux-arm64.sh`、`gridsim-v<版本>-windows-amd64.zip` |
| 部署 / 升级 | `bash gridsim-install-v<版本>-linux-amd64.sh` | 安装到 `/home/envuser/IEC/gridsim` |

调用链是 `release.sh` → `build.sh` → `make-installer.sh`。三个脚本都已存在，不要改写，也不要绕开它们。

安装包的行为：
- 目标目录已有程序：停服务，把 `config/` 备份到 `backups/config-pre-upgrade-<时间>`，清理旧文件（保留 `backups/`），解压，恢复 `config/`，启动，健康检查。
- 目标目录没有程序：解压，注册 systemd 服务 `gridsim`，启动，健康检查。
- 其它参数：`--target <dir>`、`--status`、`--start`、`--stop`、`--restart`、`--extract-only <dir>`、`--help`。

`dist/` 只保存当前版本。`build.sh` 开始打包时会删除旧版本的包。给用户交付时只给 `dist/` 里的文件路径。

### 禁止

- 不要手写自解压脚本或安装头，不要把程序解压到 `/opt` 或其它目录。默认目录是 `/home/envuser/IEC/gridsim`。
- 不要新建 `dist_package/`、`web/dist.old*/`、`*.bak`，不要在仓库根目录放 tar.gz 或安装包。
- 不要只跑 `make build-linux-amd64` 或 `go build` 就把二进制当成发行物。这些只用于开发自测。
- 不要手动 `cp` 二进制到服务器替换。手动替换不会备份配置。
- 不要发明新的部署脚本或部署方式。项目里曾有过 `deploy-local.sh`、`_remote_build.sh` 等旧脚本，已于 2026-12-13 删除，不要恢复。
- 不要随意改版本号。版本由 git tag 和提交数自动生成，例如 `3.3.6-dev+13.69061c6`。

## 2. 构建环境

- Go 在 `/usr/local/go/bin/go`，默认不在 PATH。命令前加 `PATH=/usr/local/go/bin:$PATH`。`build.sh` 会自动找到它。
- Node/npm 在 PATH 中。前端在 `web/`，`npm run build` 会先跑 `vue-tsc` 类型检查。
- 提交前检查：`go vet ./...` 和 `go test ./...` 必须通过。

## 3. 交付前的验证

不安装，只解压检查并试启动：

```bash
T=$(mktemp -d)
bash dist/gridsim-install-v<版本>-linux-amd64.sh --extract-only "$T"
ls "$T/bin" "$T/config"; cat "$T/bin/VERSION"
"$T/bin/gridsim" serve --http :18996 --config-dir "$T/config" --log-dir "$T/logs" &
P=$!; sleep 2
curl -s localhost:18996/api/v1/status
kill $P; rm -rf "$T"
```

- 用 `$!` 记下的 PID 停止测试进程。不要用 `pkill -f "<含本条命令文字的模式>"`，这样会杀掉自己的 shell。
- 已部署的服务器版本用 `curl http://<IP>:8989/api/v1/status` 查看，对比 `version` 和 `git_commit`。
- 没有 SSH 权限时，不要假装部署成功。告诉用户安装包路径和执行命令。

## 4. 运行目录与配置

```
/home/envuser/IEC/gridsim/
├── bin/          gridsim、gridsim-mcp、start.sh、stop.sh、restart.sh、VERSION
├── config/       升级时整体备份和恢复
│   ├── instances.json、users.json、auto_changes/、trends/、db/、csv/、*.xlsx
│   ├── enos/connection.json  EnOS 连接（含 AK/SK，权限 0600）
│   ├── enos/replay.json      EnOS 回放订阅
│   └── py_simulator/         Python 微电网模板
├── web/dist/     前端
├── logs/         output.log、pid、实例日志
└── backups/      安装包自动生成的配置备份
```

EnOS 配置示例是 `config/enos/*.json.example`，只放占位符。真实的 `config/enos/*.json` 已被 git 忽略，不要提交。

## 5. 安全

- 不要把 AK/SK、密码写进代码、文档、提交记录或日志。接口不回传 SK，只回末 4 位。
- 不要在脚本里写服务器密码。被删除的 `_remote_build.sh` 就犯过这个错。

## 6. 仓库里哪些文件不能动

- `samples/`、`config/*.xlsx`、`DEMO_GUIDE.md`、根目录的 `*.html` 原型和演示文稿属于用户资料。用户没有要求时不要删除或移动。
- `docs/plans/`、`docs/RELEASE-NOTES-*.md` 是历史记录，不要改写。
- API 文档只保留 `docs/API-文档.md` 一份。不要再生成 `-cleaned`、`-final`、`-fixed` 之类的副本。

## 7. 工作方式

- 先读现有脚本和文档，再动手。用户说“部署”“打包”时，按第 1 节执行。
- 用户说的路径或流程和你的理解不一致时，先问用户，不要自己另起一套。
- 回复用中文，先给结果和验证证据，再说遗留问题。
