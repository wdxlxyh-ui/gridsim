# 自然语言创建微电网场景示例

> 本文档展示如何通过自然语言指令控制 GridSim 微电网仿真

## 示例 1: 创建基本微电网

**用户指令**:
> "创建一个微电网实例，包含 10kW 光伏、20kWh 储能和 15kW 负荷"

**AI 执行过程**:

```json
// 步骤 1: 创建实例
POST /api/v1/instances
{
  "name": "微电网-光伏储能负荷",
  "protocol": "microgrid",
  "iec104_port": 2404,
  "http_enabled": true,
  "http_port": 8081
}
// 返回: {"id": "abc123", ...}

// 步骤 2: 配置拓扑
PUT /api/v1/microgrid/abc123/topology
{
  "bus_name": "10kV 母线",
  "bus_voltage_kv": 10,
  "grid_meter": {"rated_capacity_kw": 50}
}

// 步骤 3: 添加光伏
POST /api/v1/microgrid/abc123/device
{
  "type": "pv",
  "name": "光伏电站",
  "params": {"rated_power_kw": 10, "efficiency": 0.95},
  "switch": {"name": "QF_PV", "closed": true}
}

// 步骤 4: 添加储能
POST /api/v1/microgrid/abc123/device
{
  "type": "battery",
  "name": "储能系统",
  "params": {
    "capacity_kwh": 20,
    "rated_power_kw_b": 10,
    "init_soc": 50,
    "soc_min": 10,
    "soc_max": 90
  }
}

// 步骤 5: 添加负荷
POST /api/v1/microgrid/abc123/device
{
  "type": "load",
  "name": "生产负荷",
  "params": {"load_rated_kw": 15}
}

// 步骤 6: 启动实例
POST /api/v1/instances/abc123/start
```

**返回结果**:
```
已创建微电网实例 "微电网-光伏储能负荷" (ID: abc123)
- IEC104 端口: 2404
- HTTP API 端口: 8081
- 设备: 光伏电站 (10kW), 储能系统 (20kWh), 生产负荷 (15kW)
- 状态: 运行中
```

---

## 示例 2: 配置功率曲线

**用户指令**:
> "让光伏功率从 0 开始，每秒增加 0.5kW，最高到 10kW"

**AI 执行过程**:

```json
// 步骤 1: 查找光伏功率测点
GET /api/v1/microgrid/abc123/points
// 返回: 光伏功率 IOA = 16385

// 步骤 2: 配置递增策略
PUT /api/v1/instances/abc123/points/auto-change/16385
{
  "strategy": "increment",
  "enabled": true,
  "params": {
    "start_value": 0,
    "step": 0.5,
    "period_ms": 1000,
    "max_value": 10
  }
}
```

**返回结果**:
```
已为 "光伏电站_有功功率" (IOA: 16385) 配置递增策略
- 起点: 0 kW
- 步长: 0.5 kW/秒
- 最大值: 10 kW
- 当前值: 0 kW → 0.5 kW → 1.0 kW → ...
```

---

## 示例 3: EnOS 数据回放

**用户指令**:
> "把 1# 矿热炉的实时功率从 EnOS 回放到模拟器，资产 ID 是 oHAzHRrU，测点是 FF.ActivePW"

**AI 执行过程**:

```json
// 步骤 1: 创建微电网实例
POST /api/v1/instances
{
  "name": "矿热炉仿真-EnOS回放",
  "protocol": "microgrid",
  "iec104_port": 24050
}
// 返回: {"id": "xyz789"}

// 步骤 2: 添加负荷设备
POST /api/v1/microgrid/xyz789/device
{
  "type": "load",
  "name": "1#矿热炉",
  "params": {"load_rated_kw": 30000}
}

// 步骤 3: 配置 EnOS 回放
// 注意: EnOS 回放需要配置文件，这里展示 API 配置方式
// 实际使用时需确保 config/enos/connection.json 已配置

// 步骤 4: 启动实例
POST /api/v1/instances/xyz789/start
```

**返回结果**:
```
已创建微电网实例 "矿热炉仿真-EnOS回放"
- 设备: 1#矿热炉 (30MW)
- EnOS 回放: 已启用
  - 资产: oHAzHRrU
  - 测点: FF.ActivePW
  - 更新频率: 60秒
- 数据开始同步...
```

---

## 示例 4: 批量操作

**用户指令**:
> "设置关口功率 15000kW、无功 2000kvar、电压 10.2kV"

**AI 执行过程**:

```json
POST /api/v1/instances/abc123/points/batch
{
  "points": [
    {"ioa": 1, "value": 15000},
    {"ioa": 2, "value": 2000},
    {"ioa": 3, "value": 10.2}
  ]
}
```

**返回结果**:
```
批量置数成功: 3/3
- 关口表_有功功率: 15000 kW
- 关口表_无功功率: 2000 kvar
- 关口表_电压: 10.2 kV
```

---

## 示例 5: 导出点表

**用户指令**:
> "导出微电网的点表文件"

**AI 执行过程**:

```
GET /api/v1/microgrid/abc123/export-xlsx
```

**返回结果**:
```
点表已导出: microgrid_points.xlsx (18 KB)

包含测点:
- 关口表: 有功功率、无功功率、电压、频率
- 光伏: 有功功率、无功功率、辐照度、运行状态
- 储能: 有功功率、SOC、充放电状态
- 负荷: 有功功率、运行状态、开关状态

符合 IEC104 标准，可直接导入 SCADA 系统。
```

---

## 示例 6: 故障模拟

**用户指令**:
> "模拟光伏逆变器故障，功率降到 0，开关分闸"

**AI 执行过程**:

```json
// 步骤 1: 分闸
POST /api/v1/microgrid/abc123/control/dev-1?closed=false

// 步骤 2: 强制功率为 0
PUT /api/v1/instances/abc123/points/16385
{"value": 0}

// 步骤 3: 配置手动模式（不再自动变化）
PUT /api/v1/instances/abc123/points/auto-change/16385
{"strategy": "manual", "enabled": true}
```

**返回结果**:
```
故障模拟已执行:
- 光伏电站开关: 分闸
- 光伏功率: 0 kW
- 自动变化: 已禁用

SCADA 系统将收到:
- 开关状态变位 (DI)
- 功率归零 (AI 变化上送)
```

---

## 示例 7: 查询运行状态

**用户指令**:
> "查看微电网当前的运行状态"

**AI 执行过程**:

```
GET /api/v1/microgrid/abc123/dashboard
```

**返回结果**:
```
微电网运行状态:
- 状态: 运行中
- 光伏发电: 8.5 kW
- 储能功率: -3.2 kW (充电)
- 负荷功率: 12.8 kW
- 关口功率: 7.5 kW (下网)
- 储能 SOC: 68%
```

---

## 技巧总结

1. **明确设备参数**: 指定额定功率、容量等关键参数
2. **合理选择端口**: IEC104 端口避免冲突（默认 2404）
3. **分步执行**: 复杂场景先创建实例，再逐步添加设备
4. **验证结果**: 每步操作后查询状态确认
5. **善用批量操作**: 多个测点操作用 batch 接口
