# GridSim — 多协议电网仿真平台

[![Go Version](https://img.shields.io/badge/Go-1.21%2B-blue)](https://golang.org)
[![License](https://img.shields.io/badge/License-MIT-green)](LICENSE)

**IEC104 从站模拟器**，用于变电站自动化测试。支持多实例并行运行，模拟 RTU 及间隔层设备，适用于 SCADA 系统开发和集成测试。

---

## 版本历史

| 版本 | 日期 | 说明 |
|------|------|------|
| **v3.3.7** | 2026-08-18 | **管理员高级操作** — 新增密码修改、SQLite 历史数据库清理和业务配置删除；高危操作要求管理员认证、当前密码和精确确认词，并自动创建备份。 |
| **v3.3.6** | 2026-08-18 | **趋势模板持久化与运行目录优化** — 趋势模板保存到服务端 `config/trends/templates.json`，支持跨浏览器共享、旧版 `localStorage` 自动迁移；新增模板 CRUD API；实例日志改为真正使用 `--log-dir`，并按实际协议端口分目录 |
| **v3.3.5** | 2026-08-15 | **CSV 多测点回放零地址修复** — 修复合法 IOA `0` 被当作未映射而跳过的问题；映射保存原始 CSV 列号，拖拽排序或删除映射后不再错配首列和后续列 |
| **v3.3.4** | 2026-08-15 | **趋势拖拽稳定性与控制文案优化** — 修复实时趋势拖拽和缩放时可能残留旧曲线的 Canvas 重绘问题；AO/DO 明确区分当前状态线与每次写入标记，控制记录文案统一为设定值、开关状态和写入记录 |
| **v3.3.3** | 2026-08-15 | **趋势工作台 UI 重设计** — 重构实时趋势与历史查询的工业控制台布局；曲线清单替代拥挤的底部图例，支持显隐、悬停聚焦和快速移除；优化面板状态、响应式布局与稠密历史曲线渲染性能 |
| **v3.3.2** | 2026-08-15 | **趋势看板类型隔离** — 趋势页严格分为采集趋势（AI/DI/PI）、AO 控制和 DO 控制看板；混合选择会按类型自动分流，AO 不再与 AI/PI 共用数值 Y 轴；模板保留多看板结构，详情页趋势入口携带点类型 |
| **v3.3.1** | 2026-08-15 | **控制事件可视化与历史管理** — AO 使用阶梯状态曲线并叠加菱形控制事件，DO/DI 使用独立 0～1 状态轨道，避免混合量纲导致的伪斜坡和不可见事件；历史查询显示实际返回范围及保留期截断状态；支持按实例和测点清理持久化历史；默认保留期调整为 1 天 |
| **v3.3.0** | 2026-08-15 | **数据持久化、趋势与点表管理** — 新增每实例 SQLite 时序持久化（60 分钟保留）；实时趋势按源数据时间戳展示并支持固定历史查询；AI/DI/PI 按 1 秒采样且变化即时入队，AO/DO 仅记录控制写入；停止实例可上传、校验并替换 `.xlsx` 点表，替换前自动备份原文件 |
| **v3.2.0** | 2026-06-30 | **IEC104 客户端增强** — 周期总召唤（可配置周期与重试间隔）；控制模式（选择执行/直接执行）；仪表盘/配置管理/详情页前端适配（远端地址显示、协议标签区分、隐藏无关批量操作） |
| **v3.1.0** | 2026-06-20 | **UX 全新改版 Phase 4: 操作引导、Dashboard 改造、CommandPalette、性能优化** — 全局 OnboardingGuide 支持跨页面引导（基础+高级两个流程）；Dashboard 全新设计（骨架屏、统计卡片、规约分布、快捷操作）；CommandPalette 命令面板（键盘快捷操作）；PropertyPanel 属性面板 + SceneSnapshots 场景快照；MicrogridEditor 页面性能优化（IOABanner、DeviceList 组件化拆分）；QDS 品质描述 API 增强 |
| **v3.0.1** | 2026-06-14 | **AI 友好接口 + 部署指南** — OpenAPI 3.0 规范 (`/openapi.json`)；结构化错误响应（统一 `{error:{code,message,hint,candidates}}` 格式）；全局统一状态快照 (`GET /api/v1/state`)；幂等性支持 (`Idempotency-Key` 头)；场景录制回放 (`GET/POST /api/v1/recordings`)；MCP 新增 `get_state` + `get_openapi_spec` 工具（共 37 个）；发行包含 `GUIDE.md` 部署指南 |
| **v3.0.0** | 2026-06-10 | **大版本: 微电网仿真 + 接口测试 + 全新 UI** — 微电网拓扑编辑器（光伏/储能/负荷/充电桩）、实时仿真引擎、SVG 拓扑图、IOA 自动分配与冲突检测、按设备/完整点表导出；内置 Postman 风格接口测试工具（环境变量、前置/后置脚本、集合管理）；UI 全面升级（侧边栏、动画组件、品牌重塑）；项目全面重命名为 GridSim |
| **v2.5.4** | 2026-06-04 | **接口测试菜单 MCP 工具 + API 文档** — 新增 10 个 MCP 工具覆盖接口测试全流程（创建/修改/删除接口、管理环境变量、执行代理请求、修改 URL/请求体/前置后置脚本）；更新 MCP.md、API.md、GRIDSIM.md 文档 |
| **v2.5.3** | 2026-05-22 | **ECharts 实时趋势重构 + 批量读取 API** — TrendPage 全面改用 ECharts（时间轴基于真实时间戳、缩放拖拽、十字准线 tooltip）；新增 `GET /points/batch` 批量读取接口（N 次请求→1 次）；修复 goroutine nil pointer 崩溃；发行包预置 users.json + VERSION 文件 |
| **v2.5.2** | 2026-05-21 | **CSV 文件下拉选择+自动映射+MCP登录修复** — CSV 回放支持从已有文件下拉选择（共享目录+实例私有）；多列 CSV 自动按列名匹配测点 IOA（回退按序号分配）；新增 `GET /csv-files` API 和 `list_csv_files` MCP 工具；修复前端登录路径不匹配；修复 MCP write_points schema |
| **v2.5.1** | 2026-05-20 | 前端实例容量显示 — ConfigPage 顶部显示已配置/1000、运行中、已停止计数 |
| **v2.5.0** | 2026-05-20 | **CSV 多测点同步回放** — 独立卡片UI、多列CSV映射、相对/绝对时间支持、状态持久化 |
| **v2.4.0** | 2026-05-19 | **Modbus TCP + CSV 时序修复** — Modbus TCP 协议支持、CSV 回放时序控制修复、功能码/寄存器地址显示修复、实例上限 1000 |
| **v2.2.0** | 2026-05-15 | **最终版: EGC自动化测试框架+趋势页+CSV修复** — TrendPage多线SVG趋势对比, 100ms~5s轮询, CSV上传路径修复, 用户登录方案设计 |
| **v2.1.5** | 2026-05 | **修复发行包路径问题** — Web 前端路径改为基于可执行文件定位；修复 Makefile brace expansion 打包问题 |
| **v2.1.4** | 2026-05 | **修复置数功能三大问题** — 置数框缺少 @input 事件、DI 开关状态不更新、置数与策略冲突导致禁用；新增手动置数策略 UI 支持 |
| **v2.1.3** | 2026-05 | **手动置数策略** — 新增第10种自动变化策略 "manual"，引擎不自动计算，值由用户 API 置数，适用于外部系统联调场景 |
| **v2.1** | 2026-05 | **重大更新** — 实例详情页，支持测点高频刷新、置数、10种自动变化策略、批量配置、导出/导入 |
| v2.0.1 | 2026-05 | HTTP 开关控制、API 文档、iptables 防火墙自动管理 |
| v2.0 | 2026-05 | 多实例管理模式（serve 子命令）、Vue 3 Web 管理界面 |
| v1.0 | - | 传统单实例模式 |

### v3.0.1 新特性

- **AI 友好接口** — 全面优化 API 设计，让 AI Agent 高效自主操作
  - **OpenAPI 3.0 规范** — `GET /openapi.json` 返回完整 OpenAPI 3.0 文档，AI Agent 可自动发现和理解所有接口
  - **结构化错误** — 统一 `{error:{code, message, hint, candidates}}` 格式，包含错误码、修复建议和候选值
  - **全局状态快照** — `GET /api/v1/state` 一次调用获取全部实例 + 测点状态，减少 N 次轮询
  - **幂等性支持** — 写操作支持 `Idempotency-Key` 请求头，24h 内重复请求安全重试
  - **场景录制** — `GET/POST /api/v1/recordings` 记录操作序列，支持回放复现

- **MCP 工具同步** — 新增 `get_state`、`get_openapi_spec` 共 2 个工具，工具总数 37
- **部署指南** — 发行包含 `GUIDE.md`，涵盖 API、MCP、GUI 全部操作方式

### v3.3.6 新特性

- **趋势模板服务端持久化** — 「覆盖保存」「另存为」「删除」通过 `/api/v1/trend/templates` 管理，模板保存到 `config/trends/templates.json`，可跨浏览器和服务重启使用。
- **旧模板自动迁移** — 首次打开趋势页时，旧版浏览器 `localStorage` 中的 `trend_templates` 会自动迁移到服务端；迁移失败时保留兼容副本。
- **运行目录职责分离** — 配置、SQLite 历史数据、点表备份、录制文件和日志分别归档，新增 `docs/配置与运行目录结构.md`。
- **实例日志路径修正** — 实例日志真正使用 `--log-dir`，Modbus 实例按实际协议端口创建日志目录。

### v3.3.1 新特性

- **AO 控制双层展示** — AO 以阶梯曲线表示控制状态保持，并以菱形标记显示每次控制写入；同值重复控制也可见，不再用普通折线伪造渐变过程
- **二值状态独立轨道** — DI、DO 使用固定 0～1 状态轨道；DO 以圆点标记每次控制写入，避免被 AO 的大数值坐标压缩到不可见
- **历史查询范围提示** — 图表显示后端实际返回范围；查询范围超过保留窗口时明确显示截断状态和当前保留期
- **按测点清理历史** — 历史查询页可按实例选择存在历史记录的测点，经过二次确认后删除其持久化历史样本
- **默认保留期** — SQLite 历史默认保留期调整为 1440 分钟（1 天），可配置范围扩展至 1～10080 分钟

### v3.3.0 新特性

- **每实例时序持久化** — 使用 SQLite 保存最近 60 分钟的测点历史，默认采样间隔为 1 秒；服务重启后仍可查询保留窗口内的历史数据
  - AI、DI、PI：每秒写入周期样本，值变化后立即异步入队
  - AO、DO：不参与周期采样，仅在控制或写入操作发生时记录；同值重复控制也保留审计记录
- **实时与历史趋势分离** — 趋势页支持实时曲线和固定时间范围历史查询；实时曲线使用接口返回的 `updated_at`，不再将轮询时间误标为新样本时间
- **停止实例点表替换** — 「编辑点表」弹窗支持上传 `.xlsx` 文件，校验通过后原子替换当前点表并自动备份原文件
  - IEC104：校验 `point` 工作表、点类型、同类型 IOA 重复及 3 字节 IOA 地址范围
  - Modbus TCP：额外校验功能码、寄存器地址、地址边界和 32 位寄存器区间重叠
- **Modbus TCP 兼容性修复** — 修复 FC5 响应、DO 显示同步及 FC16 写寄存器映射处理

### v3.2.0 新特性

- **IEC104 客户端周期总召** — 连接就绪后自动按配置周期（默认 600s）发送总召唤，失败后按重试间隔（默认 20s）自动重试
- **控制模式切换** — 支持「选择执行」（下发前弹出确认对话框）和「直接执行」（点击即发送）两种遥控遥调模式
- **前端全面适配 IEC104 客户端**
  - 仪表盘：客户端实例显示紫色「IEC104 客户端」标签，规约分布独立统计
  - 仪表盘：实例卡片显示「远端 IP:Port」替代端口号
  - 配置管理：端口列显示远端连接地址
  - 详情页：客户端模式隐藏批量操作区域（不支持批量置数/策略）
- **配置字段扩展** — IEC104ClientConfig 新增 interrog_period、retry_delay、control_mode
- **向后兼容** — 旧配置无需修改，新字段自动使用默认值

### v3.1.0 新特性

- **操作引导 (OnboardingGuide)** — 全局引导覆盖层，支持跨页面导航
  - 基础引导：8 步快速了解核心功能，逐页引导仪表盘→配置→监控→趋势
  - 高级引导：8 步完整操作流程，从创建实例→启动→置数→策略→趋势验证
  - 全局 FAB 按钮（❓），支持在任意页面启动引导
  - 路由跳转时引导状态保持，不因页面切换中断
- **Dashboard 全新设计**
  - 骨架屏 (SkeletonScreen) 加载过渡
  - 统计卡片（总实例/运行中/已停止/在线客户端）带动画计数
  - 规约分布条形图（IEC104 / Modbus TCP / Microgrid）
  - 实例概览卡片网格（状态指示灯、端口、测点数、运行时长）
  - 快捷操作区域（新建实例、监控、趋势、接口测试）
- **CommandPalette 命令面板** — `Ctrl+K` 全局命令面板，搜索和执行快捷操作
- **PropertyPanel 属性面板** — 微电网设备快速查看/编辑
- **SceneSnapshots 场景快照** — 微电网拓扑快照保存与恢复
- **MicrogridEditor 组件化优化**
  - 拆分 10+ 子组件：DashboardCard、DeviceDialogs、DeviceList、FormulaPreview、GridMeterConfig、IOABanner、PointTable、PropertyPanel、SnapshotPanel、SvgTopology、TopologyHeader
  - 页面加载性能大幅提升
- **QDS 品质描述 API 增强** — 新增品质描述更新端点，支持遥测无效/非当前/替代/溢出/闭锁
- **其他改进**
  - 新增 `simulator_manager.py` Python 管理工具
  - 全局引导状态持久化，FAB 按钮提升至 App.vue 避免路由切换丢失
  - MicrogridEditor 删除冗余组件，减少包体积

### v3.0.0 新特性

- **微电网仿真引擎** — 完整的微电网拓扑编辑与实时仿真
  - 支持 4 种设备类型：光伏(PV)、储能(Battery)、负荷(Load)、充电桩(Charger)
  - SVG 拓扑图实时渲染，开关控制与功率流动画
  - IOA 地址自动分配与冲突检测，支持自定义测点
  - 11 种自动变化策略（递增/随机/CSV/SOC/自定义公式等）
  - 点表导出：按设备独立导出 + 完整点表汇总
- **接口测试 (API Proxy)** — 内置 Postman 风格的接口测试工具
  - 接口集合 CRUD，环境变量管理
  - 前置/后置脚本（pm sandbox），Postman v2.1 导入/导出
  - 10 个 MCP 工具支持 AI 助手直接操作
- **UI 全面升级** — 项目重命名为 GridSim，侧边栏动画组件重构
- **项目结构** — `internal/microgrid/` 新增微电网模块，`pkg/api/proxy_*.go` 新增接口测试模块

### v2.5.4 新特性

- **接口测试 MCP 工具** — 新增 10 个 MCP 工具覆盖接口测试全流程
  - `proxy_list_collections` / `proxy_create_collection` / `proxy_update_collection` / `proxy_delete_collection` — 接口集合 CRUD
  - `proxy_execute_request` — HTTP 代理请求执行
  - `proxy_list_environments` / `proxy_create_environment` / `proxy_update_environment` / `proxy_activate_environment` / `proxy_delete_environment` — 环境变量管理
- **文档更新** — MCP.md、API.md、GRIDSIM.md 全部同步更新

### v2.5.3 新特性

- **ECharts 实时趋势重构** — TrendPage 全面改用 ECharts 图表库
  - 时间轴基于测点真实 `updated_at` 时间戳，不再用数组下标推算
  - 支持缩放拖拽（鼠标滚轮 + 底部 slider），十字准线 tooltip 同时显示所有系列值
  - 图例点击显隐，8 色主题配色
  - 时间范围：5m / 15m / 30m / 1h / 2h，轮询：200ms ~ 5s
- **批量读取 API** — 新增 `GET /api/v1/instances/{id}/points/batch?ioas=X,Y,Z`
  - N 个测点从 N 次 HTTP 请求合并为 1 次，大幅降低趋势页网络开销
  - 响应含 `updated_at` 字段，与 `readPoint` 格式一致
- **崩溃修复** — `engine.go` goroutine 在 `stopTaskLocked` 删除 state 后 ticker 读到 nil 导致 panic，已加固
- **构建改进** — 发行包 `bin/VERSION` 版本号文件、`config/users.json` 预置默认用户

### v2.5.1 新特性

- **前端实例容量显示** — ConfigPage 顶部显示全局状态：已配置 X / 1000 | 运行中 | 已停止
- 调用 `/api/v1/status` 获取 MaxInstances 等全局信息，与后端保持一致

### v2.5.0 新特性

- **CSV 多测点同步回放** — 详情页新增独立"CSV 多测点回放"卡片
  - 上传多列 CSV 文件（time,value1,value2...），每列映射到不同测点
  - 支持相对时间（ms/s）和绝对时间（hh:mm:ss）两种回放模式
  - 多个测点共享同一时间基准，严格同步回放
  - 状态持久化：退出详情页再打开自动恢复运行状态
  - 向后兼容：单测点 CSV 模式完全不变
- **CSV 回放时序修复** — 基于 elapsed time 控制回放节奏，修复原逻辑一次性回放全部行的问题
- **Modbus TCP 协议支持** — 与 IEC104 并行运行，支持功能码 1/3/4/5/6/16

### v2.2.0 新特性

- **自定义公式自动变化策略** — 新增第11种策略 `custom`，支持通过按钮式编辑器构造四则运算公式
  - 支持运算符：`+`、`-`、`*`、`/`、`(`、`)`
  - 支持 2~50 个关联测点，使用 `{0}`、`{1}`... 作为占位符
  - 递归下降表达式解析器，支持括号优先级和除零保护
- **前端公式编辑器** — 弹窗中新增"自定义公式"Tab：
  - 远程搜索多选关联测点
  - 按钮式公式构造（运算符按钮 + 参数按钮）
  - 公式实时预览
  - 计算周期配置（≥100ms）
- **CSV 导入导出支持** — 策略代码 `11`，A列为IOA列表，B列为公式，C列为周期

### v2.1.3 新特性

- **手动置数策略** — 新增第10种自动变化策略"手动"，该模式下引擎不自动计算值，需通过 API 手动置数，适用于外部系统联调场景
- 导出 CSV 时，code 10 对应"手动"策略
- 导入 CSV 时，支持解析 code 10 并配置 manual 策略
- MCP 工具 `config_auto_change` 策略参数支持 `manual`

### v2.1 新特性

- **实例详情页** — 测点值 100ms~1000ms 可调高频轮询刷新
- **置数操作** — AI 数值输入、DI 开关（ON/OFF）、PI 整数输入，置数成功绿色提示
- **自动变化引擎（10种策略）**
  - 递增 / 随机 / CSV 回放 / MAX / MIN / SOC 计算 / 电量统计
  - **新增** AO关联（AO被遥控时同步更新关联点）
  - **新增** 接口更新（仅允许 HTTP API 写入，其余拒绝）
  - **新增** 手动（不自动计算，需 API 置数）
- **批量配置** — 勾选多个测点，批量应用自动变化策略
- **导出/导入** — 自动变化配置 JSON 导出/导入
- **CSV 导出** — 测点实时数据导出为 CSV（信息体地址/名称/类型/值/时间）
- **CSV 上传** — 为 CSV 回放策略上传时间序列文件
- **置数隔离** — 置数值独立存储，不随实时数据刷新覆盖

---

## 功能特性

- **双运行模式**
  - **传统模式** — 单进程 = 单端口 + 单客户端，纯 CLI
  - **服务模式** (`serve`) — 多实例生命周期管理 + Vue 3 Web 界面
- **Excel 点表配置** — 在 `.xlsx` 中定义 IOA、点类型、系数、初始值
- **完整 IEC 104 协议支持**
  - 遥测 AI (M_ME_NC_1)、遥信 DI (M_SP_NA_1)、遥脉 PI (M_IT_NA_1)
  - 遥控 DO (C_SC_NA_1)、遥调 AO (C_SE_NC_1)
  - 总召唤 (C_IC_NA_1)、电度召唤 (C_CI_NA_1)
  - 变化上送 (COT=3)
  - 品质描述 QDS：无效 / 非当前 / 替代 / 溢出 / 闭锁
- **RESTful HTTP API** — 查询、单点/批量更新、修改 QDS
- **Web 管理界面** — 实例增删改查、启停、运行监控（自动刷新）
- **仪表盘总览** — 骨架屏加载、统计卡片、规约分布、实例概览、快捷操作 (v3.1)
- **操作引导** — 全局 OnboardingGuide 跨页面引导，基础/高级双流程 (v3.1)
- **命令面板** — `Ctrl+K` 全局搜索与快捷操作 (v3.1)
- **运行统计** — 运行时长、总召唤次数、遥控次数、变化上送次数
- **单客户端限制** — 每个实例只接受一个客户端连接
- **跨平台编译** — Linux amd64/arm64、Windows amd64、`.deb` 打包
- **自动变更策略** — 11种内置策略，后台独立 goroutine 调度，实例启停自动管理
- **多规约支持** — IEC 104 + Modbus TCP 并行运行
- **MCP Server** — 提供 37 个 GridSim MCP 工具，支持 AI 助手直接控制模拟器
- **接口测试 (API Proxy)** — 内置 Postman 风格的接口测试工具，支持环境变量、前置/后置脚本、集合管理
- **AI 友好接口** — OpenAPI 3.0 规范、结构化错误、幂等性、场景录制，让 AI Agent 高效自主操作

---

## 技术栈

| 层 | 选型 |
|------|-------|
| 语言 | Go 1.21+ |
| IEC 104 库 | [go-iecp5](https://github.com/wendy512/go-iecp5) |
| Excel 解析 | [excelize](https://github.com/xuri/excelize/v2) v2 |
| 前端 | Vue 3 + TypeScript + Element Plus + ECharts |
| 构建工具 | Vite |
| 命令行 | [pflag](https://github.com/spf13/pflag) |

---

## 快速开始

### 方式一：自解压安装包（推荐，Linux）

```bash
bash gridsim-install-vX.X.X-linux-amd64.sh
# 默认部署到 /home/envuser/IEC/gridsim；已安装则自动备份并恢复 config/
# 浏览器访问 http://<服务器IP>:8989
```

安装包由 `bash release.sh` 生成，位于 `dist/`。规范见 [docs/PACKAGING.md](docs/PACKAGING.md)。

### 方式二：源码构建

```bash
# 构建前端（需要 Node.js）
cd web && npm install && npm run build && cd ..

# 构建后端
go build -o bin/gridsim ./cmd/gridsim/

# 启动服务
./bin/gridsim serve --http :8989 --config-dir ./config --log-dir ./logs

# 浏览器访问 http://localhost:8989
```

### 传统模式（单实例）

```bash
go build -o bin/gridsim ./cmd/gridsim/
./bin/gridsim -p 2404 -c samples/point.xlsx -H :8080 -l info
```

### 命令行参数

| 参数 | 缩写 | 默认值 | 说明 |
|------|------|--------|------|
| `--port` | `-p` | 2404 | IEC 104 服务端 TCP 端口（传统模式） |
| `--config` | `-c` | 必填 | `.xlsx` 配置文件路径（传统模式） |
| `--http` | `-H` | `:8989` | HTTP API 监听地址 |
| `--log` | `-l` | `info` | 日志级别: debug / info / warn / error |
| `--config-dir` | `-c` | `./config` | 配置文件目录（服务模式） |
| `--log-dir` | `-L` | `./logs` | 日志文件目录（服务模式） |

---

## 点表配置（Excel）

格式：`.xlsx`，工作表名称 `point`。

### 标准格式（IEC 104）

| 列 | 表头 | 类型 | 必填 | 说明 |
|--------|--------|------|----------|-------------|
| A | point-name | string | 是 | 测点名称，如"母线电压" |
| B | point-number | uint32 | 是 | IOA，同类型测点唯一 |
| C | value-type | string | 是 | 数据类型：FLOAT / DOUBLE / INT / BIT |
| D | point-type | string | 是 | 测点类型：AI / DI / PI / DO / AO |
| E | efficient | float64 | 是 | 系数 |
| F | base-value | float64 | 是 | 初始值 |
| G | alias | string | 否 | 别名或描述 |

### 扩展格式（Modbus TCP 复用）

支持从 Modbus 客户端工具导出的点表，直接复用。额外列会被自动忽略。

| 列 | 表头 | 说明 |
|--------|--------|------|
| A-G | 同标准格式 | 基础测点定义 |
| H | register-address | Modbus 寄存器地址 |
| I | function-code | Modbus 功能码（1/3/4/5/6/16） |
| J | value-type | Modbus 数据类型（BIT/FLOAT/DOUBLE） |
| K | group-number | 客户端分组（忽略） |
| L | call-interval | 客户端轮询间隔（忽略） |
| M | user-defined-rule | 自定义规则（忽略） |

**示例**：Modbus 客户端导出的点表可直接使用，模拟器自动忽略多余列。

### 测点类型说明

| 类型 | 中文 | 功能 | IEC 104 类型标识 | 数据 |
|------|---------|----------|----------------|------|
| AI | 遥测 YC | 模拟量监视 | M_ME_NC_1 (13) | float32, value = base × efficient |
| DI | 遥信 YX | 数字量监视 | M_SP_NA_1 (1) | bool 0/1 |
| PI | 遥脉 YM | 脉冲计数 | M_IT_NA_1 (15) | int32 |
| DO | 遥控 | 远程控制 | C_SC_NA_1 (45) | 接收外部控制，更新 DI 点 |
| AO | 遥调 | 远程调节 | C_SE_NC_1 (48) | 接收外部控制，更新 AI 点 |

---

## HTTP API

### 实例管理 API（服务模式）

| 方法 | 端点 | 说明 |
|--------|----------|-------------|
| `GET` | `/api/v1/instances` | 列出所有已配置实例 |
| `POST` | `/api/v1/instances` | 创建新实例配置 |
| `GET` | `/api/v1/instances/{id}` | 获取实例详情 |
| `PUT` | `/api/v1/instances/{id}` | 更新实例配置 |
| `DELETE` | `/api/v1/instances/{id}` | 删除实例配置 |
| `POST` | `/api/v1/instances/{id}/start` | 启动实例 |
| `POST` | `/api/v1/instances/{id}/stop` | 停止实例 |
| `POST` | `/api/v1/instances/{id}/restart` | 重启实例 |
| `GET` | `/api/v1/status` | 全局服务状态 |
| `POST` | `/api/v1/upload` | 上传 `.xlsx` 点表文件 |
| `GET` | `/api/v1/instances/{id}/point-table` | 读取停止实例的当前点表 |
| `PUT` | `/api/v1/instances/{id}/point-table` | 保存停止实例的在线编辑点表 |
| `POST` | `/api/v1/instances/{id}/point-table/upload` | 校验并替换停止实例的 `.xlsx` 点表，自动备份原文件 |
| `GET` | `/openapi.json` | OpenAPI 3.0 规范 (v3.0.1) |
| `GET` | `/api/v1/state` | 全局统一状态快照 (v3.0.1) |
| `GET` | `/api/v1/recordings` | 获取场景录制列表 (v3.0.1) |
| `POST` | `/api/v1/recordings` | 启动/停止场景录制 (v3.0.1) |

### 详情页 API（v2.1 新增）

| 方法 | 端点 | 说明 |
|--------|----------|-------------|
| `GET` | `/api/v1/instances/{id}/points` | 获取所有测点实时快照 |
| `GET` | `/api/v1/instances/{id}/points/batch?ioas=X,Y,Z` | 批量读取指定 IOA 快照（v2.5.3） |
| `GET` | `/api/v1/instances/{id}/points/{ioa}` | 获取单个测点快照 |
| `PUT` | `/api/v1/instances/{id}/points/{ioa}` | 置数（写入点值） |
| `GET` | `/api/v1/instances/{id}/points/auto-change/{ioa}` | 获取自动变化配置 |
| `PUT` | `/api/v1/instances/{id}/points/auto-change/{ioa}` | 配置自动变化 |
| `DELETE` | `/api/v1/instances/{id}/points/auto-change/{ioa}` | 删除自动变化配置 |
| `PUT` | `/api/v1/instances/{id}/points/auto-change/batch` | 批量配置自动变化 |
| `GET` | `/api/v1/instances/{id}/points/auto-change/export` | 导出自动变化配置 |
| `POST` | `/api/v1/instances/{id}/points/auto-change/import` | 导入自动变化配置 |
| `GET` | `/api/v1/instances/{id}/points/export` | 导出测点 CSV 数据 |
| `POST` | `/api/v1/instances/{id}/upload-csv` | 上传 CSV 回放文件 |

### 接口测试 API（Proxy）

| 方法 | 端点 | 说明 |
|--------|----------|-------------|
| `POST` | `/api/v1/proxy` | 执行 HTTP 代理请求 |
| `GET` | `/api/v1/proxy/collections` | 获取接口集合列表 |
| `POST` | `/api/v1/proxy/collections` | 创建/更新接口（upsert） |
| `DELETE` | `/api/v1/proxy/collections/{id}` | 删除接口 |
| `GET` | `/api/v1/proxy/environments` | 获取环境变量列表 |
| `POST` | `/api/v1/proxy/environments` | 创建/更新环境变量（upsert） |
| `POST` | `/api/v1/proxy/environments/{id}/activate` | 激活环境变量 |
| `DELETE` | `/api/v1/proxy/environments/{id}` | 删除环境变量 |

### 实例级 API（传统模式）

| 方法 | 端点 | 说明 |
|--------|----------|-------------|
| `GET` | `/api/points` | 列出所有测点 |
| `GET` | `/api/points/{ioa}` | 获取单个测点 |
| `PUT` | `/api/points/{ioa}` | 更新测点值 + 触发变化上送 |
| `POST` | `/api/points` | 批量更新测点值 |
| `PUT` | `/api/points/{ioa}/qds` | 更新品质描述 QDS |
| `GET` | `/api/status` | 服务运行状态 |

### 置数示例

```bash
# 设置遥测值
curl -X PUT http://localhost:8989/api/v1/instances/{id}/points/16385 \
  -H 'Content-Type: application/json' \
  -d '{"value": 235.5}'

# 设置遥信值（开关量）
curl -X PUT http://localhost:8989/api/v1/instances/{id}/points/5 \
  -H 'Content-Type: application/json' \
  -d '{"bool_value": true}'

# 配置自动变化（递增策略）
curl -X PUT http://localhost:8989/api/v1/instances/{id}/points/auto-change/16385 \
  -H 'Content-Type: application/json' \
  -d '{"strategy":"increment","enabled":true,"params":{"start_value":0,"step":1,"period_ms":1000,"max_value":100}}'
```

---

## 项目结构

```
├── cmd/gridsim/            入口（传统模式 + 服务模式）
├── cmd/gridsim-mcp/        MCP Server 入口（stdio）
├── internal/
│   ├── detail/            v2.1 详情页模块
│   │   ├── engine.go      自动变化调度引擎
│   │   ├── strategy.go    11种策略计算逻辑 + CSV多测点回放
│   │   ├── handler.go     详情页 HTTP API
│   │   ├── store.go       自动变化配置持久化
│   │   └── csv_replay_test.go  CSV回放自测（6场景）
│   ├── manager/           多实例生命周期管理（最多1000个）
│   ├── model/             数据模型（实例配置/状态/详情）
│   ├── storage/           JSON 配置持久化
│   └── mcp/               MCP Server（37 个 GridSim MCP 工具）
├── pkg/
│   ├── api/               HTTP API 处理器
│   ├── config/            Excel 加载器 + 测点数据模型
│   ├── errors/            统一结构化错误 (v3.0.1)
│   ├── iec104/            IEC 104 服务端
│   ├── library/           并发安全内存点表
│   ├── middleware/        幂等性中间件 (v3.0.1)
│   ├── openapi/           OpenAPI 3.0 规范生成 (v3.0.1)
│   ├── recording/         场景录制器 (v3.0.1)
│   ├── protocol/          多规约协议支持
│   │   ├── protocol.go    协议接口定义
│   │   ├── factory.go     协议工厂
│   │   ├── iec104_wrapper.go  IEC104 协议包装
│   │   └── modbus/        Modbus TCP 协议实现
│   │       ├── tcp_server.go  Modbus TCP 服务端
│   │       └── converter.go   数据类型转换
│   └── middleware/        HTTP 中间件（恢复、认证、幂等性等）
├── web/                   Vue 3 + Element Plus 前端
│   ├── src/views/
│   │   ├── ConfigPage.vue     配置管理（含实例容量显示）
│   │   ├── DashboardPage.vue  v3.1 仪表盘（骨架屏、统计卡片、快捷操作）
│   │   ├── MonitorPage.vue    运行监控
│   │   ├── DetailPage.vue     v2.1 实例详情页 + v2.5 CSV多测点回放
│   │   ├── ProxyPage.vue      接口测试（Postman风格）
│   │   ├── TrendPage.vue      v2.2 趋势对比页
│   │   └── MicrogridEditor.vue v3.0 微电网编辑（组件化优化）
│   ├── src/components/
│   │   ├── OnboardingGuide.vue  v3.1 操作引导（跨页面导航）
│   │   ├── CommandPalette.vue   v3.1 命令面板
│   │   ├── SkeletonScreen.vue   v3.1 骨架屏加载
│   │   └── microgrid/           微电网子组件（10+ 组件）
│   ├── src/composables/
│   │   └── useApiFeedback.ts    v3.1 API 反馈封装
│   ├── src/api/           Axios API 客户端
│   └── src/styles/theme.css 主题变量
├── scripts/               启停脚本
├── config/                运行时配置
├── samples/               示例点表
└── manuals/               使用手册
```

---

## 编译构建

```bash
# 本地开发
go build -o bin/gridsim ./cmd/gridsim/

# Linux amd64
make build-linux-amd64

# Linux arm64
make build-linux-arm64

# Windows amd64
make build-windows

# 全平台
make build-all

# 完整构建（含 Web UI）
make build-full

# Debian 打包
make deb-amd64    # 或 deb-arm64

# UPX 压缩（减少约 60% 体积）
make compress

# 正式发行包（= bash release.sh）
# 产物：dist/gridsim-install-v*-linux-{amd64,arm64}.sh 和 windows zip
make dist
```

上面的 `build-*` 目标只编译二进制，用于开发自测，产物不能直接交付。交付只用 `dist/` 里的安装包。

---

## 典型使用场景

### 变电站遥测仿真

```bash
# 启动模拟器（变电站 A，端口 2404）
./gridsim -p 2404 -c samples/point.xlsx -H :8080

# 通过 HTTP API 模拟电压变化
curl -X PUT http://localhost:8080/api/points/16385 \
  -H 'Content-Type: application/json' \
  -d '{"value": 235.5}'
# → IEC 104 客户端收到变化上送 (COT=3)
```

### 多实例部署

```bash
# 进程 1：220kV 变电站
./gridsim serve --http :8989 --config-dir ./config220

# 进程 2：110kV 变电站
./gridsim serve --http :8990 --config-dir ./config110
```

---

## 自动变化策略说明

| 策略 | 说明 | 适用场景 |
|--------|------|-------------|
| 递增 | 每周期 += 步长，达最大值后回起始值 | 模拟缓慢上升的遥测量 |
| 随机 | 在 [min, max] 范围内随机取值 | 模拟噪声或波动信号 |
| CSV 回放 | 按 CSV 文件定义的时间序列播放 | 回放真实录波数据 |
| MAX | 取多个 IOA 的最大值 | 联锁逻辑模拟 |
| MIN | 取多个 IOA 的最小值 | 联锁逻辑模拟 |
| SOC | 基于功率积分计算电池荷电状态 | 储能系统仿真 |
| 电量 | 基于功率积分计算累计电量 | 电能计量仿真 |
| AO关联 | 跟随指定 AO 点的遥控值变化 | 遥调联动模拟 |
| 接口更新 | 仅允许 HTTP API 写入，引擎不做计算 | 外部系统联调 |
| 手动 | 不自动计算，需 API 置数 | 外部系统联调 |
| 自定义公式 | 支持四则运算公式，2~50个关联测点 | 复杂联动模拟 |

---

## License

MIT
