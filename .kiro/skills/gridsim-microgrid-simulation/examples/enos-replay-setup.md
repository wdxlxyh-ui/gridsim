# EnOS 数据回放配置指南

> 本文档说明如何配置远景能源 EnOS 平台数据回放

## 概述

EnOS 数据回放允许 GridSim 从远景能源物联网平台获取真实设备的历史数据，并自动更新到模拟器的测点上。适用于：

- 重现历史运行场景
- 算法验证（使用真实数据）
- 故障复现分析
- 培训演示

## 配置文件

### 1. 连接配置

文件路径: `config/enos/connection.json`

权限: `0600` (仅所有者可读写)

```json
{
  "code": "PROJECT_CODE",
  "apigw_address": "ag-cn5.envisioniot.com",
  "access_key": "YOUR_ACCESS_KEY",
  "secret_key": "YOUR_SECRET_KEY",
  "org_id": "YOUR_ORG_ID"
}
```

| 字段 | 说明 |
|------|------|
| code | 项目代码（自定义） |
| apigw_address | EnOS API 网关地址 |
| access_key | 访问密钥 |
| secret_key | 秘密密钥 |
| org_id | 组织 ID |

### 2. 回放配置

文件路径: `config/enos/replay.json`

```json
{
  "enabled": true,
  "fetch_interval_sec": 60,
  "lookback_sec": 120,
  "delay_sec": 30,
  "target_lag_sec": 120,
  "subscriptions": [
    {
      "asset_id": "oHAzHRrU",
      "point_ids": ["FF.ActivePW"]
    }
  ]
}
```

| 字段 | 说明 | 默认值 |
|------|------|--------|
| enabled | 是否启用回放 | true |
| fetch_interval_sec | 拉取间隔（秒） | 60 |
| lookback_sec | 回看时长（秒） | 120 |
| delay_sec | 延迟（秒） | 30 |
| target_lag_sec | 目标滞后（秒） | 120 |
| subscriptions | 订阅列表 | - |

## 使用示例

### 示例 1: 回放矿热炉功率

**已知信息**:
- 资产 ID: `oHAzHRrU`
- 测点 ID: `FF.ActivePW`
- 测点名称: 1#矿热炉实时功率

**配置步骤**:

1. 编辑 `config/enos/connection.json`:
```json
{
  "code": "EGC_FF1",
  "apigw_address": "ag-cn5.envisioniot.com",
  "access_key": "ccec675a-3c1e-4be4-b392-093405bc9ddd",
  "secret_key": "bf6dc870-eefa-4bc0-bf51-7a4fcef95431",
  "org_id": "o17610177312541187"
}
```

2. 编辑 `config/enos/replay.json`:
```json
{
  "enabled": true,
  "fetch_interval_sec": 60,
  "subscriptions": [
    {
      "asset_id": "oHAzHRrU",
      "point_ids": ["FF.ActivePW"]
    }
  ]
}
```

3. 创建微电网实例并启动:
```bash
curl -X POST http://localhost:8989/api/v1/instances \
  -H "Content-Type: application/json" \
  -d '{
    "name": "矿热炉仿真",
    "protocol": "microgrid",
    "iec104_port": 2404
  }'

curl -X POST http://localhost:8989/api/v1/instances/{id}/start
```

4. 数据开始同步，SCADA 系统可连接 IEC104 端口读取数据

### 示例 2: 多设备回放

**场景**: 回放风电场多台风机数据

```json
{
  "enabled": true,
  "fetch_interval_sec": 60,
  "subscriptions": [
    {
      "asset_id": "KkQMfuGv",
      "point_ids": ["WGEN.GenActivePW", "WNAC.TheoryActivePW"]
    },
    {
      "asset_id": "dJp4c1BG",
      "point_ids": ["GS.Soc", "GS.HolderLevel"]
    }
  ]
}
```

## EnOS API 测试

### 获取测点数据

```bash
# 使用 curl 测试 EnOS API
curl -X POST "https://ag-cn5.envisioniot.com/tsdb-service/v2.0/points" \
  -H "Content-Type: application/json" \
  -d '{
    "orgId": "o17610177312541187",
    "assetIds": "oHAzHRrU",
    "pointIds": "FF.ActivePW",
    "startTime": "2026-12-13T00:00:00+08:00",
    "endTime": "2026-12-13T01:00:00+08:00"
  }' \
  --user "ccec675a-3c1e-4be4-b392-093405bc9ddd:bf6dc870-eefa-4bc0-bf51-7a4fcef95431"
```

### 响应示例

```json
{
  "code": 0,
  "msg": "OK",
  "data": {
    "items": [
      {
        "assetId": "oHAzHRrU",
        "pointId": "FF.ActivePW",
        "points": [
          {
            "timestamp": 1734038400000,
            "value": 25430.5
          }
        ]
      }
    ]
  }
}
```

## 安全注意事项

1. **凭据保护**: 
   - 配置文件权限必须是 `0600`
   - 不要在代码仓库中提交真实凭据
   - 使用示例文件（`.json.example`）作为模板

2. **网络要求**:
   - GridSim 服务器必须能访问 EnOS API 网关
   - 如有防火墙，需开放 443 端口

3. **API 限制**:
   - EnOS API 有频率限制
   - 建议拉取间隔不小于 60 秒
   - 大量测点可分批订阅

## 故障排查

### 问题 1: 数据不更新

检查项:
1. 实例是否启动: `GET /api/v1/instances/{id}`
2. 回放是否启用: `config/enos/replay.json` 中 `enabled: true`
3. 网络是否连通: `curl https://ag-cn5.envisioniot.com`
4. 日志是否有错误: `logs/instances/{id}/`

### 问题 2: 认证失败

检查项:
1. AK/SK 是否正确
2. 组织 ID 是否匹配
3. API 网关地址是否正确

### 问题 3: 数据延迟

调整参数:
- 减小 `delay_sec` (但不建议低于 30)
- 减小 `target_lag_sec`
- 检查网络延迟

## 最佳实践

1. **增量订阅**: 先测试单个测点，确认正常后再扩展
2. **合理间隔**: 生产环境建议 60 秒间隔，测试环境可缩短
3. **监控日志**: 定期检查日志，及时发现异常
4. **备份配置**: 修改前备份 `connection.json` 和 `replay.json`
