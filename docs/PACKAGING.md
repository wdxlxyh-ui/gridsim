# GridSim 打包结构规范

> **此文档为强制规范，任何打包脚本和部署操作必须遵守。人和 AI 助手都一样。**
>
> 最后更新: 2026-12-13

---

## 标准发行包结构

### Linux (amd64 / arm64)

```
gridsim-v{VERSION}-linux-amd64/
├── bin/
│   ├── gridsim                    # 主程序二进制
│   ├── gridsim-mcp                # MCP Server 二进制（必含）
│   ├── VERSION                    # 版本号文件，内容为纯版本号字符串（必含）
│   ├── start.sh                   # 启动脚本（必含，位于 bin/ 内）
│   ├── stop.sh                    # 停止脚本（必含，位于 bin/ 内）
│   └── restart.sh                 # 重启脚本（必含，位于 bin/ 内）
├── config/
│   ├── instances.json             # 空实例配置 '[]'
│   └── users.json                 # 预置用户配置（必含）
├── logs/
│   └── .gitkeep
├── resources/
│   └── .gitkeep
├── web/dist/                      # Vue3 前端构建产物
│   ├── index.html
│   └── assets/
│       ├── css/
│       └── js/
└── samples/                       # 示例点表（可选）
    └── point.xlsx
```

### Windows (amd64)

```
gridsim-v{VERSION}-windows-amd64/
├── bin/
│   ├── gridsim.exe
│   ├── gridsim-mcp.exe
│   └── VERSION
├── scripts/                       # Windows: bat 脚本放 scripts/
│   ├── start.bat
│   ├── stop.bat
│   └── restart.bat
├── config/
│   ├── instances.json
│   └── users.json
├── logs/
│   └── .gitkeep
├── resources/
│   └── .gitkeep
└── web/dist/
```

---

## 关键规则

| 规则 | 说明 |
|---|---|
| **bin/ 统一存放** | Linux 包中，gridsim + gridsim-mcp + VERSION + 启停脚本全部在 `bin/` 目录 |
| **MCP 二进制必含** | 每个平台包必须包含对应架构的 `gridsim-mcp` |
| **VERSION 文件必含** | 位于 `bin/VERSION`，内容为版本号（如 `3.0.0`） |
| **users.json 必含** | 从 `config/users.json` 复制到包内 `config/users.json` |
| **resources/ 必含** | 即使只有 `.gitkeep`，目录必须存在 |
| **Linux 脚本位置** | `start.sh` / `stop.sh` / `restart.sh` 放在 `bin/` 内，**不是** `scripts/` |
| **Windows 脚本位置** | `start.bat` / `stop.bat` / `restart.bat` 放在 `scripts/` 内 |

---

## 打包方式

**唯一的发行链路**：`release.sh` → `build.sh` → `make-installer.sh`。`make dist` 只是调用 `release.sh`。

```bash
bash release.sh            # 完整构建（前端 + 三平台 + 安装包）
bash release.sh --fast     # 跳过 vue-tsc 类型检查
bash release.sh --skip-web # 只编译后端，沿用现有 web/dist

# dist/ 中只保留当前版本，旧版本包在构建开始时被删除：
#   dist/gridsim-install-v{VERSION}-linux-amd64.sh   ← Linux 交付物
#   dist/gridsim-install-v{VERSION}-linux-arm64.sh   ← Linux 交付物
#   dist/gridsim-v{VERSION}-windows-amd64.zip        ← Windows 交付物
#   dist/gridsim-v{VERSION}-linux-*.tar.gz           ← 安装包内嵌载荷，不单独交付
```

Go 不在 PATH 时，`build.sh` 会自动查找 `/usr/local/go/bin/go`。

禁止的做法：
- 不要手写自解压脚本或安装头，不要把程序解压到 `/opt` 等其它目录。
- 不要另建 `dist_package/`、`dist.old/` 之类的打包目录，也不要在仓库根目录放 tar.gz。
- 不要手动 `cp` 二进制到服务器替换，统一用安装包升级，否则配置不会备份。

## 部署方式

```bash
scp dist/gridsim-install-v{VERSION}-linux-amd64.sh user@server:/tmp/
ssh user@server "bash /tmp/gridsim-install-v{VERSION}-linux-amd64.sh"
```

- 默认部署目录：`/home/envuser/IEC/gridsim`（环境变量 `GRIDSIM_DEPLOY_DIR` 或 `--target <dir>` 可覆盖）。
- 已安装：停服务 → 备份 `config/` 到 `backups/config-pre-upgrade-<时间>` → 清理旧文件（保留 `backups/`）→ 解压 → 恢复 `config/` → 启动 → 健康检查。
- 未安装：解压 → 注册 systemd 服务 `gridsim` → 启动 → 健康检查。
- 其它参数：`--status`、`--start`、`--stop`、`--restart`、`--extract-only <dir>`、`--help`。

`config/` 下的全部内容（实例、用户、自动变化策略、`enos/` 连接与回放配置、点表、数据库）都会在升级时保留。

---

## 打包前检查清单

- [ ] `bin/gridsim` 存在且可执行
- [ ] `bin/gridsim-mcp` 存在且可执行
- [ ] `bin/VERSION` 文件内容为正确版本号
- [ ] `bin/start.sh` / `stop.sh` / `restart.sh` 存在且有执行权限（Linux）
- [ ] `config/instances.json` 内容为 `[]`
- [ ] `config/users.json` 从源码 `config/users.json` 复制
- [ ] `logs/.gitkeep` 存在
- [ ] `resources/.gitkeep` 存在
- [ ] `web/dist/index.html` 存在（前端已构建）
- [ ] `config/py_simulator/` 存在（Linux，Python 微电网模板）

验证方法（不安装，只解压检查并试启动）：

```bash
T=$(mktemp -d)
bash dist/gridsim-install-v{VERSION}-linux-amd64.sh --extract-only "$T"
ls "$T/bin" "$T/config"; cat "$T/bin/VERSION"
```

---

## build.sh 打包步骤参考

每个平台执行：

1. 创建目录结构: `bin/`, `config/`, `logs/`, `resources/`, `web/dist/`
2. 复制二进制: `gridsim` + `gridsim-mcp` → `bin/`
3. 写入版本号: `VERSION` → `bin/`
4. 复制脚本: `start.sh` / `stop.sh` / `restart.sh` → `bin/`（Linux）；`.bat` → `scripts/`（Windows）
5. 复制配置: `instances.json`(空) + `users.json` + `py_simulator/` → `config/`
6. 复制前端: `web/dist/*` → `web/dist/`
7. 创建占位: `logs/.gitkeep` + `resources/.gitkeep`；复制 `GUIDE.md`、`README.md`
8. 打包: `tar czf`（Linux）/ `zip`（Windows）
9. Linux 包交给 `make-installer.sh` 生成 `gridsim-install-v*.sh`
