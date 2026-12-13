# EnOS 回放增强方案

日期：2026-12-13
状态：设计方案

## 1. 需求分析

### 1.1 联动使用 EnOS 配置

**现状**：GridSim 已有完整的 EnOS 项目管理系统：
- `config/enos/projects.json` 存储所有 EnOS 项目配置
- 每个项目包含：连接信息（API 地址、AK/SK、OU）、测点列表
- 自动变化策略 `enos_replay` 可以引用这些项目

**问题**：Python 微电网的 TSDB 回放引擎和 Go 策略使用的是**两套独立的配置**：
- Go 策略：使用 `projects.json`，通过 `GlobalEnOSSource` 访问
- Python TSDB：使用 `enos_config.json` + `replay_config.json`

**目标**：让两者共享同一套 EnOS 配置，避免重复配置。

### 1.2 回放模式多样化

你提到三种回放场景：

1. **直接回放**：回放值直接写入测点（当前实现）
2. **取小值**：回放值与目标值取小后写入
3. **1:1 展示**：回放值 1:1 映射到测点（当前实现其实就是 1:1）

**业务场景**：
- 回放理论功率时，需要与目标功率取小，模拟实际出力受限于计划值
- 有时只需要展示理论功率曲线，不需要取小

## 2. 方案设计

### 2.1 配置联动：统一使用 EnOS 项目

**方案 A（推荐）：Python TSDB 读取 Go 的 EnOS 配置**

```
config/enos/
├── projects.json        # 主配置（Go 和 Python 共享）
└── connection.json      # 旧版配置（已废弃，仅迁移用）

config/py_instances/{id}/config/
├── enos_project.json    # 只存项目引用，不存凭据
└── replay.json          # 回放订阅配置
```

**enos_project.json 示例**：
```json
{
  "project_id": "prj-abc123",
  "name": "包头铁合金"
}
```

**Python 侧修改**：
```python
# replay_provider.py
class ReplayProvider:
    def _load_enos_config(self):
        # 读取共享的 projects.json
        projects_path = os.path.join(self.config_dir, "enos", "projects.json")
        with open(projects_path) as f:
            projects = json.load(f)
        
        # 找到指定的项目
        project_id = self._load_project_ref()
        for p in projects:
            if p["id"] == project_id:
                return p["connection"]
        
        raise ValueError(f"EnOS 项目 {project_id} 不存在")
```

**优势**：
- 统一管理，一处修改全局生效
- Python 不需要单独存储 AK/SK
- 与 Go 策略使用同一套测点定义

### 2.2 回放模式扩展

在 `StrategyParams` 中新增参数：

```go
// EnOS 回放处理模式
EnOSOutputMode string `json:"enos_output_mode,omitempty"` 
// "direct" - 直接写入（默认）
// "min_with_target" - 与目标测点取小
// "max_with_target" - 与目标测点取大

EnOSTargetIOA uint32 `json:"enos_target_ioa,omitempty"` 
// 目标测点 IOA，用于取小/取大计算
```

**实现逻辑**：

```go
// enos.go
func (sr *strategyRunner) enosWrite(cfg *model.AutoChangeConfig, st *enosRunState, value float64) {
    // 根据 output_mode 处理
    switch cfg.Params.EnOSOutputMode {
    case "min_with_target":
        if targetPoint, ok := sr.store.Get(cfg.Params.EnOSTargetIOA); ok {
            value = math.Min(value, targetPoint.Value)
        }
    case "max_with_target":
        if targetPoint, ok := sr.store.Get(cfg.Params.EnOSTargetIOA); ok {
            value = math.Max(value, targetPoint.Value)
        }
    case "direct", "":
        // 直接使用回放值
    }
    
    // 写入测点
    p, err := sr.store.SetValue(cfg.PointIOA, value)
    // ...
}
```

### 2.3 前端界面扩展

在自动变化策略配置界面中：

```
┌─────────────────────────────────────────────────────────┐
│ EnOS 回放配置                                            │
├─────────────────────────────────────────────────────────┤
│ 项目：[包头铁合金 ▼]                                     │
│ 测点：[理论功率 WT_TheoryActivePW ▼]                     │
│ 模式：[实时跟随 ▼] [历史回放 ▼]                          │
│                                                         │
│ 输出模式：[直接写入 ▼] [取小值 ▼] [取大值 ▼]             │
│                                                         │
│ ┌─ 取小值配置 ─────────────────────────────────────┐   │
│ │ 目标测点：[计划功率 Plan_WT ▼]                    │   │
│ │ 说明：回放值与计划值取小后写入                      │   │
│ └──────────────────────────────────────────────────┘   │
│                                                         │
│ 初始值：[0] （取到 EnOS 数据前写入）                      │
│ 采样周期：[1000] ms                                      │
└─────────────────────────────────────────────────────────┘
```

## 3. 实施步骤

### Phase 1：配置联动（优先级高）

1. **Python TSDB 读取共享配置**
   - 修改 `replay_provider.py`，读取 `config/enos/projects.json`
   - 添加项目引用配置 `enos_project.json`
   - 移除独立的 `enos_config.json`

2. **验证测试**
   - 确保 Python 和 Go 使用相同的凭据
   - 测试修改凭据后两边同时生效

### Phase 2：输出模式扩展

1. **后端扩展**
   - 在 `StrategyParams` 添加 `EnOSOutputMode` 和 `EnOSTargetIOA`
   - 在 `enos.go` 实现取小/取大逻辑
   - 添加参数校验

2. **前端扩展**
   - 在策略配置表单中添加输出模式选择
   - 动态显示目标测点选择器

3. **测试验证**
   - 单元测试：各种输出模式
   - 集成测试：理论功率回放 + 计划取小

### Phase 3：文档和示例

1. 更新 API 文档
2. 编写使用示例
3. 更新用户手册

## 4. 兼容性考虑

### 4.1 旧配置迁移

- 现有的 `enos_config.json` 自动迁移到 `projects.json`
- 迁移后保留旧文件，标记为已废弃
- 前端提示用户使用新的项目管理

### 4.2 版本控制

- 新参数使用默认值确保向后兼容
- `EnOSOutputMode` 默认为 `direct`，行为与现在一致
- 未配置 `EnOSTargetIOA` 时跳过取小逻辑

## 5. 示例场景

### 场景 1：回放理论功率与计划取小

**需求**：模拟风电实际出力受限于计划值

**配置**：
```json
{
  "strategy": "enos_replay",
  "period_ms": 1000,
  "enos_project_id": "prj-abc123",
  "enos_point_ref": "pt-theory-pw",
  "enos_mode": "realtime",
  "enos_output_mode": "min_with_target",
  "enos_target_ioa": 10001
}
```

**结果**：
- 测点 10001 是计划功率
- 回放的理论功率与计划值取小后写入
- 展示的是"受限后的实际出力"

### 场景 2：直接展示理论功率

**需求**：只展示理论功率曲线，不取小

**配置**：
```json
{
  "strategy": "enos_replay",
  "period_ms": 1000,
  "enos_project_id": "prj-abc123",
  "enos_point_ref": "pt-theory-pw",
  "enos_mode": "realtime",
  "enos_output_mode": "direct"
}
```

**结果**：
- 理论功率直接写入测点
- 可以在趋势图上对比计划和理论

## 6. 风险与限制

1. **取小计算需要目标测点实时值**
   - 如果目标测点没有值，取小会失败
   - 建议：目标测点也需要配置数据源（计划策略或另一个 EnOS 回放）

2. **Python TSDB 的联动需要修改**
   - 当前 Python 使用独立配置
   - 需要修改 Python 代码读取共享配置
   - 可以分阶段实施，先实现 Go 策略的输出模式

3. **历史回放的时间对齐**
   - 理论功率和计划功率需要同一时刻的数据
   - EnOS API 返回的时间戳可能有延迟
   - 建议：使用相同的历史时间范围查询

## 7. 待确认

1. **Python TSDB 是否需要联动？**
   - 如果只在 Go 策略中使用 EnOS 回放，可以先实现输出模式
   - Python TSDB 的联动可以后续再做

2. **取小值的业务语义？**
   - 是否需要同时保留理论功率和取小后的值？
   - 还是用一个测点展示取小后的结果即可？

3. **是否有其他输出模式需求？**
   - 取大值？
   - 求和？
   - 其他公式计算？

---

**下一步**：确认需求后开始实施 Phase 1（配置联动）或 Phase 2（输出模式扩展）。
