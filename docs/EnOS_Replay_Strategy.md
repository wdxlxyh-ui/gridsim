# EnOS 实时数据回放策略

## 功能概述

GridSim 支持从 EnOS 平台实时拉取历史数据，并通过 IEC104 协议对外提供回放服务。该功能适用于以下场景：

- **历史场景复现**：将历史运行数据通过 IEC104 协议重新推送给 SCADA 系统
- **系统测试**：使用真实历史数据测试上位机系统
- **培训演示**：在不影响生产系统的情况下进行培训

## 架构说明

```
EnOS 平台
    ↓ API 拉取
EnOS Provider (全局)
    ↓ 值查询
策略引擎 (每个实例)
    ↓ 更新测点
IEC104 服务端
    ↓ 协议推送
SCADA/上位机系统
```

## 配置步骤

### 1. 配置 EnOS 连接

在 `config/enos/connection.json` 中配置 EnOS 连接信息：

```json
{
  "code": "baotou_fe1",
  "apigw_address": "ag-cn5.envisioniot.com",
  "access_key": "YOUR_ACCESS_KEY",
  "secret_key": "YOUR_SECRET_KEY",
  "org_id": "YOUR_ORG_ID"
}
```

### 2. 配置回放订阅

在 `config/enos/replay.json` 中配置需要订阅的资产和测点：

```json
{
  "enabled": true,
  "fetch_interval_sec": 60,
  "lookback_sec": 120,
  "delay_sec": 30,
  "target_lag_sec": 120,
  "replay_start_time": "",
  "subscriptions": [
    {
      "asset_id": "KkQMfuGv",
      "point_ids": ["WGEN.GenActivePW", "WNAC.TheoryActivePW"]
    },
    {
      "asset_id": "sb7U1v3b",
      "point_ids": ["METER.ActivePW"]
    }
  ]
}
```

配置说明：

| 参数 | 说明 | 默认值 |
|------|------|--------|
| `enabled` | 是否启用回放 | true |
| `fetch_interval_sec` | 拉取间隔（秒） | 60 |
| `lookback_sec` | 每次拉取的回溯时长（秒） | 120 |
| `delay_sec` | 数据延迟（秒），用于等待 EnOS 数据入库 | 30 |
| `target_lag_sec` | 目标滞后（秒），实时模式下的回放时刻偏移 | 120 |
| `replay_start_time` | 固定回放起始时间，格式 `YYYY-MM-DD HH:MM:SS`，留空为实时模式 | "" |

### 3. 启动 EnOS Provider

通过 Web 界面或 API 启动：

**Web 界面**：
1. 登录 GridSim（需要管理员权限）
2. 进入「EnOS配置」页面
3. 配置连接信息和订阅列表
4. 点击「启动」按钮

**API 调用**：

```bash
# 启动
curl -X POST http://localhost:8989/api/v1/enos/start

# 查看状态
curl http://localhost:8989/api/v1/enos/status

# 停止
curl -X POST http://localhost:8989/api/v1/enos/stop
```

### 4. 配置测点使用 EnOS 回放策略

在实例详情页面，为需要回放的测点配置 `EnOS回放` 策略：

1. 选择测点，点击「自动变化」
2. 选择「EnOS回放」策略
3. 填写参数：
   - **EnOS资产ID**：如 `KkQMfuGv`
   - **EnOS测点ID**：如 `WGEN.GenActivePW`
   - **回放倍速**：0.1-10，1.0 为实时速度
   - **缓冲时长**：数据缓冲时间（分钟）
   - **初始值**：无数据时的默认值

## 工作原理

### 实时模式

当 `replay_start_time` 为空时，Provider 以实时模式运行：

1. 每 `fetch_interval_sec` 秒从 EnOS 拉取最近 `lookback_sec` 秒的数据
2. 拉取的数据存储在内存缓存中，按时间戳排序
3. 策略引擎查询时，返回当前时刻减去 `target_lag_sec` 秒对应的数据值
4. 使用"保持最近值"策略：返回不大于查询时刻的最后一个值

### 固定回放模式

当设置了 `replay_start_time` 时，Provider 以固定回放模式运行：

1. 从指定的起始时间开始回放
2. 回放时刻随墙钟时间同步推进
3. 拉取的数据窗口为回放时刻附近的数据

## API 参考

### GET /api/v1/enos/status

获取 EnOS Provider 状态。

响应：
```json
{
  "initialized": true,
  "running": true,
  "last_fetch_ok": true,
  "last_fetch_time": "2026-11-02T10:30:00Z",
  "cache_stats": {
    "KkQMfuGv:WGEN.GenActivePW": {
      "count": 120,
      "earliest": "10:00:00",
      "latest": "10:30:00",
      "last_value": 15000.5
    }
  },
  "connection": {
    "code": "baotou_fe1",
    "apigw_address": "ag-cn5.envisioniot.com",
    "org_id": "your_org_id"
  }
}
```

### POST /api/v1/enos/start

启动 EnOS Provider。

### POST /api/v1/enos/stop

停止 EnOS Provider。

### GET /api/v1/enos/cache-stats

获取缓存统计信息。

### GET /api/v1/enos/config

获取当前配置。

### PUT /api/v1/enos/config

保存配置。

请求体：
```json
{
  "connection": { ... },
  "replay": { ... }
}
```

## 注意事项

1. **权限要求**：EnOS 配置页面仅管理员可见
2. **密钥安全**：Secret Key 在 API 响应中只显示末 4 位
3. **缓存过期**：数据默认保留 10 分钟，超期自动清理
4. **网络要求**：GridSim 服务器需要能访问 EnOS API 地址
5. **性能建议**：订阅的测点数量不宜过多，建议控制在 50 个以内

## 故障排查

### Provider 无法启动

1. 检查 `connection.json` 是否存在且格式正确
2. 检查 Access Key 和 Secret Key 是否有效
3. 检查网络是否能访问 EnOS API 地址

### 数据不更新

1. 检查 Provider 是否在运行
2. 查看日志中的拉取错误信息
3. 确认 EnOS 测点 ID 是否正确
4. 检查数据延迟设置是否合理

### 缓存为空

1. 确认 EnOS 中对应时间范围有数据
2. 检查 `lookback_sec` 和 `delay_sec` 设置是否合理
3. 确认订阅的测点 ID 是否正确
