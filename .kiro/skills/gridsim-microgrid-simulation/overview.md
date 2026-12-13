# GridSim 微电网仿真控制技能

> 版本: 1.1.0 | 适用: GridSim 3.3.x+

## 技能概述

本技能允许 AI 助手通过 MCP 工具或 REST API 控制 GridSim 微电网仿真平台，支持两种仿真引擎：

### 1. Go 微电网 (microgrid 协议)
- **特点**: Go 语言内置引擎，响应快，配置简单
- **适用**: 快速原型验证、基础仿真场景
- **API 前缀**: `/api/v1/microgrid/`

### 2. Python 微电网 (modbus_bridge 协议)
- **特点**: Python 脚本引擎，支持 CSV 曲线和 EnOS 数据回放
- **适用**: 复杂仿真场景、真实数据回放、算法验证
- **API 前缀**: `/api/v1/py-microgrid/`

## 核心功能

| 功能 | Go 微电网 | Python 微电网 |
|------|:---------:|:-------------:|
| 创建实例 | ✅ | ✅ |
| 添加设备 | ✅ API 动态添加 | ✅ device.json 配置 |
| 测点读写 | ✅ | ✅ |
| 自动变化策略 | ✅ | ✅ |
| CSV 曲线回放 | ❌ | ✅ |
| EnOS 数据回放 | ❌ | ✅ |
| 点表导出 | ✅ XLSX | ✅ XLSX (EnOS 格式) |

## 适用场景

1. **自动化测试**: 为 SCADA/EMS 系统生成模拟数据源
2. **算法验证**: 使用真实历史数据验证控制算法
3. **数据回放**: 重现历史运行数据，分析故障原因
4. **培训演示**: 生成典型的微电网运行曲线

## 前提条件

### 部署要求

- GridSim 服务已部署并运行（默认端口 8989）
- MCP 客户端支持 stdio 传输
- Python 3.x 环境（仅 Python 微电网需要）

### 网络要求

- GridSim 服务可访问
- EnOS API 可访问（如需回放功能）

## 工具清单

本技能使用 GridSim MCP 的 37 个工具：

| 类别 | 工具数量 | 核心功能 |
|------|---------|----------|
| 实例管理 | 11 | 创建、启动、停止、删除实例 |
| 测点操作 | 17 | 读写、批量操作、自动变化、CSV 回放 |
| 微电网 | 10+ | 拓扑、设备、仪表盘、导出 |
| 接口测试 | 9 | HTTP 代理、环境变量管理 |

详细工具参数见 `guides/mcp-tools-reference.md`。

## 典型工作流

### 工作流 1: Python 微电网 + EnOS 回放（推荐）

```
用户: "把 1# 矿热炉的实时功率数据从 EnOS 回放到模拟器"

AI 执行步骤:
1. create_instance (protocol=modbus_bridge)
   - 配置 modbus_port, device_json
2. POST /instances/{id}/start
3. GET /py-microgrid/{id}/dashboard (确认运行状态)
4. POST /py-microgrid/{id}/tsdb-test (验证 EnOS 连接)
   - apigw_address, org_id, access_key, secret_key
   - asset_id: oHAzHRrU
   - point_id: FF.ActivePW
5. 配置 replay_config.json (订阅数据源)
6. GET /py-microgrid/{id}/export-points (导出点表)
```

### 工作流 2: Go 微电网快速原型

```
用户: "创建一个包含 10kW 光伏、20kWh 储能的微电网"

AI 执行步骤:
1. create_instance (protocol=microgrid)
2. PUT /microgrid/{id}/topology
3. POST /microgrid/{id}/device (type=pv, rated_power_kw=10)
4. POST /microgrid/{id}/device (type=battery, capacity_kwh=20)
5. POST /instances/{id}/start
6. GET /microgrid/{id}/dashboard
```

### 工作流 3: CSV 曲线回放

```
用户: "用 my_curve.csv 文件回放光伏功率曲线"

AI 执行步骤:
1. POST /py-microgrid/{id}/upload-curve (上传 CSV)
2. 更新 device.json 中的 csv_file 字段
3. POST /instances/{id}/restart
4. 监控数据更新
```

## 验证结果

本技能已在以下环境验证：

| 验证项 | 实例类型 | 方法 | 结果 |
|--------|----------|------|------|
| 创建实例 | Python | POST /instances | ✅ ID: befcee93036a |
| 启动实例 | Python | POST /instances/{id}/start | ✅ running |
| 仪表盘数据 | Python | GET /py-microgrid/{id}/dashboard | ✅ 7 设备 |
| 测点读取 | Python | GET /instances/{id}/points/1000 | ✅ value: 42 |
| 测点写入 | Python | PUT /instances/{id}/points/3000 | ✅ changed: true |
| 导出点表 | Python | GET /py-microgrid/{id}/export-points | ✅ 46KB XLSX |
| EnOS 连接测试 | Python | POST /py-microgrid/{id}/tsdb-test | ✅ 可达 |

**测试环境**: GridSim v3.3.6-dev+18.1576fef  
**测试时间**: 2026-12-13

## EnOS 回放凭据

本次验证使用的 EnOS 配置：

| 项目 | 值 |
|------|-----|
| API 网关 | ag-cn5.envisioniot.com |
| 组织 ID | o17610177312541187 |
| 资产 ID | oHAzHRrU (1#矿热炉) |
| 测点 | FF.ActivePW |

## 安全注意事项

1. **凭据保护**: EnOS AK/SK 通过加密文件存储，不在日志或 API 响应中暴露
2. **端口隔离**: 每个实例使用独立的 Modbus/IEC104 端口
3. **权限控制**: 可选 JWT 认证，按角色限制操作权限

## 文档导航

- `guides/mcp-tools-reference.md` - MCP 工具完整参数
- `guides/py-microgrid-reference.md` - Python 微电网详细指南
- `examples/natural-language-scenarios.md` - 自然语言交互示例
- `examples/enos-replay-setup.md` - EnOS 回放配置

## 快速开始

```bash
# 检查服务状态
curl http://localhost:8989/api/v1/status

# 创建 Python 微电网实例
curl -X POST http://localhost:8989/api/v1/instances \
  -H "Content-Type: application/json" \
  -d '{"name":"测试","protocol":"modbus_bridge"}'

# 导出点表
curl -o points.xlsx \
  http://localhost:8989/api/v1/py-microgrid/{id}/export-points
```
