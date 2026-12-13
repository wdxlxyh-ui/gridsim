# EnOS 回放增强实施记录

日期：2026-12-13
状态：**已完成**

## 已完成的修改

### 1. Go 策略输出模式扩展

**修改文件**：`internal/model/detail.go`

新增参数：
```go
EnOSOutputMode string `json:"enos_output_mode,omitempty"` // direct | min_with_target | max_with_target
EnOSTargetIOA  uint32 `json:"enos_target_ioa,omitempty"`  // 目标测点 IOA
```

**修改文件**：`internal/detail/enos.go`

新增输出模式处理逻辑：
```go
func (sr *strategyRunner) enosWrite(cfg *model.AutoChangeConfig, st *enosRunState, value float64) {
    switch cfg.Params.EnOSOutputMode {
    case "min_with_target":
        if targetPoint, ok := sr.store.Get(cfg.Params.EnOSTargetIOA); ok {
            value = min(value, targetPoint.Value)
        }
    case "max_with_target":
        if targetPoint, ok := sr.store.Get(cfg.Params.EnOSTargetIOA); ok {
            value = max(value, targetPoint.Value)
        }
    }
    // 写入测点...
}
```

**修改文件**：`internal/detail/enos.go`

新增参数校验：
- 输出模式无效时返回错误
- 取小/取大模式必须指定目标测点

### 2. Python TSDB 复用 EnOS 配置

**修改文件**：`config/py_simulator/src/datasource/replay_provider.py`

新增 `EnOSConfig` 类：
- 读取 `config/enos/projects.json`（与 Go 策略共享）
- 通过项目 ID 获取连接信息和测点配置

新增输出模式支持：
- `direct`：直接写入回放值
- `min_with_target`：与目标测点取小
- `max_with_target`：与目标测点取大

### 3. 前端界面扩展

**修改文件**：`web/src/views/DetailPage.vue`

新增输出模式配置界面：
- 输出模式下拉框（直接写入/与目标测点取小/与目标测点取大）
- 目标测点选择器（仅在取小/取大模式下显示）
- 实时说明文字

### 4. 单元测试

**新增测试**：`internal/detail/enos_test.go`

```go
func TestNormalizeEnOSParamsOutputMode(t *testing.T)  // 参数校验测试
func TestEnOSOutputModeMinWithTarget(t *testing.T)    // 取小测试
func TestEnOSOutputModeMaxWithTarget(t *testing.T)    // 取大测试
func TestEnOSOutputModeDirectIgnoresTarget(t *testing.T) // 直接模式测试
func TestEnOSOutputModeMinWithoutTargetValue(t *testing.T) // 缺少目标值测试
```

所有测试通过。

## 配置示例

### Go 策略配置（实时功率 = min(AO目标功率, EnOS理论功率)）

```json
{
  "strategy": "enos_replay",
  "period_ms": 1000,
  "enos_project_id": "prj-abc123",
  "enos_point_ref": "pt-theory-pw",
  "enos_mode": "realtime",
  "enos_output_mode": "min_with_target",
  "enos_target_ioa": 10001,
  "enos_init_value": 0
}
```

说明：
- 测点 10001 是 AO 目标功率
- EnOS 测点 `pt-theory-pw` 是理论功率
- 实时功率 = min(目标功率, 理论功率)

### Python TSDB 配置

`config/py_instances/{id}/replay_config.json`:
```json
{
  "subscriptions": [
    {
      "project_id": "prj-abc123",
      "point_ref": "pt-theory-pw",
      "output_mode": "min_with_target",
      "target_point": "pt-target-pw",
      "interval_sec": 1
    }
  ]
}
```

## 发行包

**版本**：v3.3.6-dev+17.3633c98

**文件**：
- `dist/gridsim-install-v3.3.6-dev-17.3633c98-linux-amd64.sh`
- `dist/gridsim-install-v3.3.6-dev-17.3633c98-linux-arm64.sh`
- `dist/gridsim-v3.3.6-dev-17.3633c98-windows-amd64.zip`

## 提交记录

1. **1ebc2c8**: feat(enos): 项目化配置、实时跟随与历史回放双模式、策略联动数据通道
2. **3633c98**: feat(enos): add output mode for EnOS replay strategy
3. **979b173**: feat(web): add output mode UI for EnOS replay strategy

## 部署步骤

### 1. 备份配置
```bash
cp -r /home/envuser/IEC/gridsim/config /home/envuser/IEC/gridsim/config.bak.$(date +%Y%m%d)
```

### 2. 部署发行包
```bash
scp dist/gridsim-install-v3.3.6-dev-17.3633c98-linux-amd64.sh user@server:/tmp/
ssh user@server "bash /tmp/gridsim-install-v3.3.6-dev-17.3633c98-linux-amd64.sh"
```

### 3. 验证部署
```bash
curl http://localhost:8989/api/v1/status
```

## 测试验证

### 1. 后端测试
```bash
go test ./internal/detail/... -run "Output" -v
```

所有测试通过：
- TestNormalizeEnOSParamsOutputMode
- TestEnOSOutputModeMinWithTarget
- TestEnOSOutputModeMaxWithTarget
- TestEnOSOutputModeDirectIgnoresTarget
- TestEnOSOutputModeMinWithoutTargetValue

### 2. 前端构建
```bash
cd web && npm run build
```

构建成功，无错误。

### 3. 发行包构建
```bash
bash release.sh
```

构建成功：
- Linux amd64 安装包：12M
- Linux arm64 安装包：11M
- Windows amd64 压缩包：12M

---

**实施时间**：2026-12-13
**实施人**：AI Assistant
**状态**：✅ 已完成，待部署测试
