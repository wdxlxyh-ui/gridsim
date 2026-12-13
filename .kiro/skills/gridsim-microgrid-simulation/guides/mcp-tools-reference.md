# GridSim MCP 工具参数参考

> 更新日期: 2026-12-13 | MCP 工具数量: 37

## 目录

1. [实例管理工具](#1-实例管理工具)
2. [微电网工具](#2-微电网工具)
3. [测点数据工具](#3-测点数据工具)
4. [自动变化工具](#4-自动变化工具)
5. [CSV 回放工具](#5-csv-回放工具)
6. [接口测试工具](#6-接口测试工具)
7. [全局工具](#7-全局工具)

---

## 1. 实例管理工具

### list_instances

列出所有已配置的模拟器实例。

**参数**: 无

**返回示例**:
```json
{
  "instances": [
    {
      "id": "8369bdac462a",
      "name": "微电网仿真",
      "protocol": "microgrid",
      "iec104_port": 24050,
      "status": "running"
    }
  ]
}
```

---

### get_instance

获取单个实例的详细配置信息。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| id | string | 是 | 实例 ID |

---

### create_instance

创建新的模拟器实例。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| name | string | 是 | 实例名称 |
| iec104_port | integer | 是 | IEC104 端口号 |
| protocol | string | 否 | 协议类型: iec104/modbus_tcp/microgrid |
| xlsx_file | string | 条件 | 点表文件路径（microgrid 可选） |
| http_enabled | boolean | 否 | 是否启用 HTTP API |
| http_port | integer | 否 | HTTP 端口 |

**示例 - 创建微电网实例**:
```json
{
  "name": "我的微电网",
  "iec104_port": 2404,
  "protocol": "microgrid",
  "http_enabled": true,
  "http_port": 8081
}
```

---

### update_instance

更新实例配置。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| id | string | 是 | 实例 ID |
| ... | ... | 否 | 其他可更新字段 |

---

### delete_instance

删除实例（如正在运行会先停止）。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| id | string | 是 | 实例 ID |

---

### start_instance

启动指定实例。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| id | string | 是 | 实例 ID |

**返回**:
```json
{ "id": "8369bdac462a", "status": "ok" }
```

---

### stop_instance

停止指定实例。

---

### restart_instance

重启实例（如未运行则直接启动）。

---

### get_server_status

获取模拟器全局状态。

**返回**:
```json
{
  "version": "3.3.6-dev",
  "git_commit": "1576fef",
  "configured": 5,
  "running": 2,
  "stopped": 3,
  "max": 1000
}
```

---

## 2. 微电网工具

### microgrid_get_topology

获取微电网拓扑结构。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | 实例 ID |

**返回示例**:
```json
{
  "bus_name": "10kV 母线",
  "bus_voltage_kv": 10,
  "devices": [
    {
      "id": "dev-1",
      "type": "load",
      "name": "1#矿热炉",
      "ioa_base": 101,
      "params": {
        "load_rated_kw": 30000,
        "power_factor": 0.95
      }
    }
  ]
}
```

---

### microgrid_update_topology

更新微电网拓扑。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | 实例 ID |
| topology | object | 是 | 完整拓扑 JSON |

---

### microgrid_add_device

向微电网添加设备。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | 实例 ID |
| type | string | 是 | 设备类型: pv/battery/load/charger |
| name | string | 是 | 设备名称 |
| params | object | 是 | 设备参数（见下表） |
| switch | object | 否 | 开关配置 |
| control_mode | string | 否 | 控制模式: local/remote |

**设备参数表**:

| 设备类型 | 必填参数 | 可选参数 |
|----------|----------|----------|
| pv (光伏) | rated_power_kw | efficiency |
| battery (储能) | capacity_kwh, rated_power_kw_b | init_soc, soc_min, soc_max, eff |
| load (负荷) | load_rated_kw | power_factor |
| charger (充电桩) | charger_rated_kw | charger_eff |

**示例 - 添加矿热炉**:
```json
{
  "instance_id": "8369bdac462a",
  "type": "load",
  "name": "1#矿热炉",
  "params": {
    "load_rated_kw": 30000,
    "power_factor": 0.95
  },
  "switch": {
    "name": "QF_FF1",
    "closed": true,
    "controllable": true
  }
}
```

---

### microgrid_update_device

更新设备配置。

---

### microgrid_delete_device

删除设备。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | 实例 ID |
| device_id | string | 是 | 设备 ID |

---

### microgrid_control_switch

控制设备开关状态。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | 实例 ID |
| device_id | string | 是 | 设备 ID |
| closed | boolean | 是 | true=合闸, false=分闸 |

---

### microgrid_get_dashboard

获取仪表盘数据。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | 实例 ID |

**返回示例**:
```json
{
  "status": "running",
  "total_pv_kw": 10.5,
  "total_load_kw": 25.3,
  "grid_power_kw": 14.8,
  "battery_soc": 75
}
```

---

### microgrid_get_points

获取微电网所有测点。

**返回示例**:
```json
{
  "points": [
    {
      "ioa": 101,
      "name": "负荷1_有功功率",
      "point_type": "AI",
      "value": 25000,
      "unit": "kW",
      "can_toggle": true,
      "local_mode": false
    }
  ]
}
```

---

### microgrid_export_xlsx

导出微电网点表为 Excel 文件。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | 实例 ID |

**返回**: 二进制 XLSX 文件

---

## 3. 测点数据工具

### list_points

列出实例的所有测点及其当前值。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | 实例 ID |

---

### read_point

读取单个测点的当前值。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | 实例 ID |
| ioa | integer | 是 | 信息体地址 |

---

### read_points

批量读取多个测点的当前值。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | 实例 ID |
| ioas | array[integer] | 是 | IOA 列表 |

---

### write_point

写入单个测点的值。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | 实例 ID |
| ioa | integer | 是 | 信息体地址 |
| value | number | 条件 | AI 测点的浮点值 |
| bool_value | boolean | 条件 | DI 测点的布尔值 |
| int_value | integer | 条件 | PI 测点的整数值 |

**示例 - 设置功率值**:
```json
{
  "instance_id": "8369bdac462a",
  "ioa": 101,
  "value": 25000.5
}
```

---

### write_points

批量写入多个测点的值。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | 实例 ID |
| points | array | 是 | 测点数组 |

**示例**:
```json
{
  "instance_id": "8369bdac462a",
  "points": [
    {"ioa": 1, "value": 15000.5},
    {"ioa": 2, "value": 2000.3},
    {"ioa": 101, "value": 25000}
  ]
}
```

---

## 4. 自动变化工具

### config_auto_change

配置测点的自动变化策略。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | 实例 ID |
| ioa | integer | 是 | 信息体地址 |
| strategy | string | 是 | 策略类型（见下表） |
| enabled | boolean | 否 | 是否启用 |
| params | object | 是 | 策略参数 |

**策略类型表**:

| 策略 | 类型名 | 参数说明 |
|------|--------|----------|
| 递增 | increment | start_value, step, period_ms, max_value |
| 随机 | random | min_value, max_value, period_ms, decimal_places |
| CSV回放 | csv | csv_file, time_format, time_unit, csv_column_map |
| 取大 | max | para_a (IOA列表), para_b (关联IOA) |
| 取小 | min | 同 max |
| SOC计算 | soc | init_soc, rated_cap, power_ioa, integral_ms |
| 电量统计 | energy | init_energy, stat_type, energy_power_ioa |
| AO关联 | aofollow | follow_ao_ioa |
| 接口更新 | apiupdate | api_init_value |
| 手动 | manual | 无参数 |
| 自定义公式 | custom | custom_ioas, custom_formula, period_ms |

**示例 - 配置递增策略**:
```json
{
  "instance_id": "8369bdac462a",
  "ioa": 101,
  "strategy": "increment",
  "enabled": true,
  "params": {
    "start_value": 10000,
    "step": 100,
    "period_ms": 1000,
    "max_value": 25000
  }
}
```

---

### get_auto_change

获取测点的自动变化配置。

---

### delete_auto_change

删除测点的自动变化配置。

---

### batch_config_auto_change

批量配置多个测点的自动变化。

---

## 5. CSV 回放工具

### upload_csv

上传 CSV 时间序列文件。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | 实例 ID |
| file_content | string | 是 | CSV 文件内容（Base64 编码） |
| filename | string | 是 | 文件名 |

---

### list_csv_files

列出可用的 CSV 回放文件。

---

### config_csv_replay

配置 CSV 多测点同步回放。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| instance_id | string | 是 | 实例 ID |
| csv_file | string | 是 | CSV 文件名 |
| time_format | string | 否 | relative/absolute |
| time_unit | string | 否 | ms/s |
| csv_loop | boolean | 否 | 是否循环 |
| mappings | array | 是 | 列到测点映射 |

---

## 6. 接口测试工具

### proxy_execute_request

执行 HTTP 请求。

**参数**:
| 名称 | 类型 | 必填 | 说明 |
|------|------|------|------|
| request_id | string | 是 | 请求 ID |
| variables | object | 否 | 临时变量覆盖 |

---

### proxy_list_collections

获取所有接口集合。

---

### proxy_create_collection

创建接口或文件夹。

---

### proxy_create_environment

创建环境变量组。

---

## 7. 全局工具

### list_files

列出 config 目录下所有点表文件。

---

### get_protocols

查询模拟器支持的协议类型。

**返回**:
```json
{
  "protocols": ["iec104", "modbus_tcp", "microgrid", "iec104_client", "modbus_bridge"]
}
```

---

## 使用限制

| 资源 | 限制 |
|------|------|
| 最大实例数 | 1000 |
| 单实例最大测点 | 10000 |
| 自动变化最小周期 | 100ms |
| 公式关联测点 | 最多 50 个 |
| CSV 映射测点 | 最多 10 个 |
| 文件上传大小 | 最大 10MB |
