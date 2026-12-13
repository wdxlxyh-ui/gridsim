# Python 微电网实例 (modbus_bridge) 参考指南

> 更新日期: 2026-12-13

## 概述

Python 微电网实例使用 `modbus_bridge` 协议，结合 Python 仿真引擎和 Modbus TCP/IEC104 桥接，提供更灵活的微电网仿真能力。

## 与 Go 微电网的区别

| 特性 | Go 微电网 (microgrid) | Python 微电网 (modbus_bridge) |
|------|----------------------|-------------------------------|
| 协议 | microgrid | modbus_bridge |
| API 前缀 | /api/v1/microgrid/ | /api/v1/py-microgrid/ |
| 仿真引擎 | Go 内置 | Python 脚本 |
| 数据源 | 内置/CSV | CSV/EnOS TSDB |
| 设备配置 | API 动态添加 | device.json 配置 |
| 曲线文件 | 不支持 | 支持 CSV 曲线回放 |
| EnOS 回放 | 配置文件 | API 配置 |

## 创建实例

### 请求

```bash
POST /api/v1/instances
Content-Type: application/json

{
  "name": "Python微电网实例",
  "protocol": "modbus_bridge",
  "modbus_bridge_config": {
    "script_dir": "py_simulator",
    "modbus_port": 5021,
    "poll_interval_ms": 1000,
    "device_json": "config/device.json"
  },
  "http_enabled": true,
  "http_port": 8081
}
```

### 参数说明

| 参数 | 类型 | 说明 |
|------|------|------|
| script_dir | string | Python 脚本目录 (默认 py_simulator) |
| modbus_port | int | Modbus TCP 端口 |
| poll_interval_ms | int | 轮询间隔 (毫秒) |
| device_json | string | 设备配置文件路径 |

## 设备配置 (device.json)

### 结构

```json
{
  "start_time": "14:19",
  "Devices": [
    {"Meter": [...]},
    {"PV": [...]},
    {"EV": [...]},
    {"BESS": [...]},
    {"Load": [...]}
  ]
}
```

### 设备类型

#### 电表 (Meter)

```json
{
  "DeviceKey": "Meter_01",
  "slave_id": 1
}
```

#### 光伏 (PV)

```json
{
  "DeviceKey": "PV_01",
  "ratedPower": 100,
  "mode": 0,
  "csv_file": "pv_curve.csv",
  "slave_id": 2
}
```

| 参数 | 说明 |
|------|------|
| ratedPower | 额定功率 (kW) |
| mode | 0=CSV曲线, 1=手动 |
| csv_file | CSV 曲线文件 |

#### 储能 (BESS)

```json
{
  "DeviceKey": "BESS_01",
  "ratedCapacity": 12000,
  "maxChargePower": 9900,
  "maxDischargePower": 9900,
  "socMax": 100,
  "socMin": 0,
  "initial_soc": 0.5,
  "slave_id": 5
}
```

#### 充电桩 (EV)

```json
{
  "DeviceKey": "EV_01",
  "PUB_CONN.RatedPW": 22,
  "charger_type": "AC",
  "charge_schedule": [
    {"start": "03:30", "stop": "04:30"}
  ],
  "slave_id": 4
}
```

#### 负荷 (Load)

```json
{
  "DeviceKey": "LOAD_001",
  "base_power": 50,
  "mode": 0,
  "csv_file": "load_curve.csv",
  "slave_id": 8
}
```

## API 端点

### 仪表盘

```
GET /api/v1/py-microgrid/{id}/dashboard
```

**响应示例**:
```json
{
  "status": "running",
  "device_count": 7,
  "grid_power_kw": 486,
  "total_pv_kw": 0,
  "total_load_kw": 20,
  "total_bat_kw": 444,
  "battery_soc": 51.06,
  "battery": [...],
  "pv": [...],
  "load": [...],
  "charger": [...]
}
```

### 拓扑

```
GET /api/v1/py-microgrid/{id}/topology
```

**响应示例**:
```json
{
  "bus_name": "AC Bus",
  "bus_voltage": 0.4,
  "modbus_port": 5021,
  "devices": [
    {
      "id": "PV_01",
      "type": "PV",
      "slave_id": 2,
      "point_count": 9,
      "ioa_base": 2000
    }
  ]
}
```

### 曲线管理

```
GET /api/v1/py-microgrid/{id}/curves
POST /api/v1/py-microgrid/{id}/upload-curve
```

**上传曲线**:
```bash
curl -X POST \
  -F "file=@my_curve.csv" \
  http://localhost:8989/api/v1/py-microgrid/{id}/upload-curve
```

### 导出点表

```
GET /api/v1/py-microgrid/{id}/export-points
```

返回符合 EnOS 标准的 Excel 点表文件。

### EnOS TSDB 配置

```
GET /api/v1/py-microgrid/{id}/tsdb-config
POST /api/v1/py-microgrid/{id}/tsdb-test
```

**测试 EnOS 连接**:
```json
POST /api/v1/py-microgrid/{id}/tsdb-test
{
  "apigw_address": "ag-cn5.envisioniot.com",
  "org_id": "YOUR_ORG_ID",
  "access_key": "YOUR_AK",
  "secret_key": "YOUR_SK",
  "asset_id": "YOUR_ASSET",
  "point_id": "YOUR_POINT"
}
```

**响应**:
```json
{
  "success": true,
  "message": "API 网关 ag-cn5.envisioniot.com:443 可达"
}
```

## 测点地址分配

| 设备类型 | IOA 基地址 | 测点数 |
|----------|------------|--------|
| Meter | 1000 | 1 |
| PV | 2000 | 9 |
| BESS | 3000/3100/3200 | 12 |
| EV | 4000 | 11 |
| Load | 5000 | 1 |

### 常用测点

| IOA | 名称 | 说明 |
|-----|------|------|
| 1000 | Meter_01.METER.ActivePW | 关口功率 |
| 2000 | PV_01.INV.GenActivePW | 光伏功率 |
| 3000 | BESS_01.BS.ActivePW | 储能功率 |
| 3001 | BESS_01.BS.Soc | 储能 SOC |

## 测点操作

通过标准测点 API 操作：

```bash
# 读取
GET /api/v1/instances/{id}/points/3000

# 写入
PUT /api/v1/instances/{id}/points/3000
{"value": 500}

# 批量
POST /api/v1/instances/{id}/points/batch
{"points": [{"ioa": 3000, "value": 500}]}
```

## CSV 曲线格式

### 光伏曲线 (pv_curve.csv)

```csv
time,power
00:00,0
06:00,0
07:00,10
12:00,100
18:00,10
20:00,0
```

### 负荷曲线 (load_curve.csv)

```csv
time,power
00:00,30
08:00,50
12:00,80
18:00,60
22:00,40
```

## EnOS 回放配置

### 配置文件位置

实例工作目录下：
- `config/enos_config.json` - EnOS 连接
- `config/replay_config.json` - 回放参数

### 通过 API 配置

目前需要手动编辑配置文件或通过文件上传方式更新。

### 回放模式

1. **实时模式**: 从 EnOS 拉取实时数据
2. **回放模式**: 回放历史时间段数据

## 自然语言示例

### 创建带光伏和储能的微电网

```
用户: "创建一个 Python 微电网，包含 100kW 光伏和 12MWh 储能"

AI 步骤:
1. 创建 device.json 配置光伏和储能设备
2. POST /api/v1/instances (protocol=modbus_bridge)
3. POST /api/v1/instances/{id}/start
4. GET /api/v1/py-microgrid/{id}/dashboard 确认运行状态
```

### 配置矿热炉数据回放

```
用户: "把矿热炉数据从 EnOS 回放到模拟器"

AI 步骤:
1. 确认实例已启动
2. POST /api/v1/py-microgrid/{id}/tsdb-test 验证连接
3. 编辑 config/replay_config.json 配置订阅
4. 重启实例使配置生效
```

## 故障排查

### 实例无法启动

检查项:
1. Python 环境: `python3 --version`
2. 依赖包: `pip list | grep modbus`
3. 脚本目录: `ls py_simulator/`
4. 设备配置: `cat config/device.json`

### 数据不更新

检查项:
1. Modbus 端口是否被占用
2. CSV 文件是否存在
3. poll_interval_ms 是否合理
4. 查看实例日志

### EnOS 连接失败

检查项:
1. 网络连通: `curl https://ag-cn5.envisioniot.com`
2. AK/SK 是否正确
3. 组织 ID 是否匹配
4. 资产/测点是否存在
