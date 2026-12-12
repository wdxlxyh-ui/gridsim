# 发行与部署规则（必读）

完整规则见仓库根目录 `AGENTS.md`。以下几条必须遵守：

1. 打包只用 `bash release.sh`（`make dist` 等同）。产物在 `dist/`：`gridsim-install-v<版本>-linux-{amd64,arm64}.sh` 和 Windows zip。
2. 部署和升级只用 `bash gridsim-install-v<版本>-linux-amd64.sh`。默认目录是 `/home/envuser/IEC/gridsim`。已安装时，安装包会自动备份并恢复 `config/`。
3. 不要手写安装脚本，不要解压到 `/opt`，不要新建 `dist_package/`、`dist.old/`、`*.bak`，不要在根目录放 tar.gz。
4. `make build-*` 和 `go build` 只用于开发自测，产物不能交付。
5. Go 在 `/usr/local/go/bin`，不在 PATH。提交前跑 `go vet ./...` 和 `go test ./...`。
6. 没有 SSH 权限时，不要声称已部署。给出安装包路径和执行命令。
