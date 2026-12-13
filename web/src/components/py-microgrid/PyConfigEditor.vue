<template>
  <div class="py-config-editor">
    <!-- Save button (sticky top bar) -->
    <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:12px;padding:10px 16px;background:var(--el-bg-color);border-radius:8px;border:1px solid var(--el-border-color);position:sticky;top:0;z-index:10">
      <span style="font-size:13px;color:var(--el-text-color-secondary)">{{ disabled ? '⚠️ 实例运行中，配置为只读' : '📝 编辑设备配置后点击右侧保存' }}</span>
      <el-button type="primary" :disabled="disabled" :loading="saving" @click="handleSave">保存配置</el-button>
    </div>

    <!-- Global config -->
    <el-card shadow="never" style="margin-bottom:12px">
      <template #header><span style="font-weight:600">全局设置</span></template>
      <el-form label-width="100px" :disabled="disabled">
        <el-form-item label="仿真起始时间">
          <el-input v-model="localConfig.start_time" placeholder="HH:MM" style="width:150px" />
          <span style="font-size:12px;color:#6b7280;margin-left:8px">PV/Load曲线从此时间开始</span>
        </el-form-item>
      </el-form>
    </el-card>

    <!-- Device list by type -->
    <el-card shadow="never" v-for="devType in deviceTypes" :key="devType.key" style="margin-bottom:12px">
      <template #header>
        <div style="display:flex;justify-content:space-between;align-items:center">
          <span style="font-weight:600">{{ devType.icon }} {{ devType.label }} ({{ getDevices(devType.key).length }})</span>
          <el-button v-if="devType.key !== 'Meter'" size="small" type="primary" :disabled="disabled" @click="addDevice(devType.key)">添加{{ devType.label }}</el-button>
          <span v-else style="font-size:12px;color:#94a3b8">固定1台，自动汇总功率</span>
        </div>
      </template>
      <div v-if="getDevices(devType.key).length === 0" style="color:#94a3b8;text-align:center;padding:12px">
        暂无{{ devType.label }}设备
      </div>
      <div v-for="(dev, idx) in getDevices(devType.key)" :key="dev.DeviceKey" class="device-form-card">
        <div class="device-form-header">
          <span style="font-weight:600">{{ dev.DeviceKey }}</span>
          <el-button v-if="devType.key !== 'Meter'" size="small" type="danger" text :disabled="disabled" @click="removeDevice(devType.key, idx)">删除</el-button>
        </div>
        <!-- PV -->
        <el-form v-if="devType.key === 'PV'" label-width="110px" :disabled="disabled" size="small">
          <el-row :gutter="12">
            <el-col :span="8"><el-form-item label="设备标识"><el-input v-model="dev.DeviceKey" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="额定功率(kW)"><el-input-number v-model="dev.ratedPower" :min="0" :max="99999" style="width:100%" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="Slave ID"><el-input-number v-model="dev.slave_id" :min="1" :max="247" style="width:100%" /></el-form-item></el-col>
          </el-row>
          <el-row :gutter="12">
            <el-col :span="8"><el-form-item label="出力模式"><el-select v-model="dev.mode" style="width:100%"><el-option :value="0" label="CSV曲线回放" /><el-option :value="1" label="正弦曲线" /></el-select></el-form-item></el-col>
            <el-col :span="8" v-if="dev.mode === 0"><el-form-item label="CSV文件"><el-select v-model="dev.csv_file" style="width:100%" allow-create filterable><el-option v-for="f in curveFiles" :key="f" :value="f" :label="f" /></el-select></el-form-item></el-col>
          </el-row>
        </el-form>
        <!-- BESS -->
        <el-form v-if="devType.key === 'BESS'" label-width="120px" :disabled="disabled" size="small">
          <el-row :gutter="12">
            <el-col :span="8"><el-form-item label="设备标识"><el-input v-model="dev.DeviceKey" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="额定容量(kWh)"><el-input-number v-model="dev.ratedCapacity" :min="1" style="width:100%" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="Slave ID"><el-input-number v-model="dev.slave_id" :min="1" :max="247" style="width:100%" /></el-form-item></el-col>
          </el-row>
          <el-row :gutter="12">
            <el-col :span="8"><el-form-item label="最大充电(kW)"><el-input-number v-model="dev.maxChargePower" :min="0" style="width:100%" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="最大放电(kW)"><el-input-number v-model="dev.maxDischargePower" :min="0" style="width:100%" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="初始SOC"><el-input-number v-model="dev.initial_soc" :min="0" :max="1" :step="0.1" :precision="2" style="width:100%" /></el-form-item></el-col>
          </el-row>
          <el-row :gutter="12">
            <el-col :span="8"><el-form-item label="SOC上限"><el-input-number v-model="dev.socMax" :min="0" :max="100" style="width:100%" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="SOC下限"><el-input-number v-model="dev.socMin" :min="0" :max="100" style="width:100%" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="标称电压(V)"><el-input-number v-model="dev.voltage_nominal" :min="0" style="width:100%" /></el-form-item></el-col>
          </el-row>
          <el-row :gutter="12">
            <el-col :span="8"><el-form-item label="充电效率(%)"><el-input-number v-model="dev.chargeEfficiency" :min="0" :max="100" :step="1" :precision="1" style="width:100%" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="放电效率(%)"><el-input-number v-model="dev.dischargeEfficiency" :min="0" :max="100" :step="1" :precision="1" style="width:100%" /></el-form-item></el-col>
            <el-col :span="8"><el-tooltip content="往返效率 = 充电效率 × 放电效率，典型值 85-95%" placement="top"><el-form-item label="往返效率"><span style="font-size:13px;color:var(--el-text-color-regular)">{{ ((dev.chargeEfficiency || 95) * (dev.dischargeEfficiency || 95) / 100).toFixed(1) }}%</span></el-form-item></el-tooltip></el-col>
          </el-row>
        </el-form>
        <!-- EV -->
        <el-form v-if="devType.key === 'EV'" label-width="120px" :disabled="disabled" size="small">
          <el-row :gutter="12">
            <el-col :span="8"><el-form-item label="设备标识"><el-input v-model="dev.DeviceKey" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="额定功率(kW)"><el-input-number v-model="dev['PUB_CONN.RatedPW']" :min="0" style="width:100%" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="Slave ID"><el-input-number v-model="dev.slave_id" :min="1" :max="247" style="width:100%" /></el-form-item></el-col>
          </el-row>
          <el-row :gutter="12">
            <el-col :span="8"><el-form-item label="充电器类型"><el-select v-model="dev.charger_type" style="width:100%"><el-option value="AC" /><el-option value="DC" /></el-select></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="相模式"><el-select v-model="dev.phase_mode" style="width:100%"><el-option :value="1" label="单相" /><el-option :value="3" label="三相" /></el-select></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="电压(V)"><el-input-number v-model="dev.voltage" :min="100" :max="600" style="width:100%" /></el-form-item></el-col>
          </el-row>
          <el-row :gutter="12">
            <el-col :span="8"><el-form-item label="功率因数"><el-input-number v-model="dev.power_factor" :min="0" :max="1" :step="0.01" :precision="2" style="width:100%" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="最小功率(kW)"><el-input-number v-model="dev['PUB_CONN.MinChargePW']" :min="0" style="width:100%" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="充电系数"><el-input-number v-model="dev.charge_factor" :min="0" :max="2" :step="0.1" :precision="2" style="width:100%" /></el-form-item></el-col>
          </el-row>
          <el-row :gutter="12">
            <el-col :span="8"><el-form-item label="线损(%)"><el-input-number v-model="dev.lineLoss" :min="0" :max="20" :step="0.5" :precision="1" style="width:100%" /></el-form-item></el-col>
          </el-row>
          <el-form-item label="充电时段">
            <div v-for="(sch, si) in (dev.charge_schedule || [])" :key="si" style="display:flex;gap:8px;margin-bottom:4px;align-items:center">
              <el-input v-model="sch.start" placeholder="开始 HH:MM" style="width:120px" />
              <span>~</span>
              <el-input v-model="sch.stop" placeholder="结束 HH:MM" style="width:120px" />
              <el-button size="small" text type="danger" @click="dev.charge_schedule.splice(si, 1)">删除</el-button>
            </div>
            <el-button size="small" @click="addSchedule(dev)">添加时段</el-button>
          </el-form-item>
        </el-form>
        <!-- Load -->
        <el-form v-if="devType.key === 'Load'" label-width="110px" :disabled="disabled" size="small">
          <el-row :gutter="12">
            <el-col :span="8"><el-form-item label="设备标识"><el-input v-model="dev.DeviceKey" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="基础功率(kW)"><el-input-number v-model="dev.base_power" :min="0" style="width:100%" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="Slave ID"><el-input-number v-model="dev.slave_id" :min="1" :max="247" style="width:100%" /></el-form-item></el-col>
          </el-row>
          <el-row :gutter="12">
            <el-col :span="8"><el-form-item label="出力模式"><el-select v-model="dev.mode" style="width:100%"><el-option :value="0" label="CSV曲线回放" /><el-option :value="1" label="随机波动" /></el-select></el-form-item></el-col>
            <el-col :span="8" v-if="dev.mode === 0"><el-form-item label="CSV文件"><el-select v-model="dev.csv_file" style="width:100%" allow-create filterable><el-option v-for="f in curveFiles" :key="f" :value="f" :label="f" /></el-select></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="线损(%)"><el-input-number v-model="dev.lineLoss" :min="0" :max="20" :step="0.5" :precision="1" style="width:100%" /></el-form-item></el-col>
          </el-row>
        </el-form>
        <!-- Wind -->
        <el-form v-if="devType.key === 'Wind'" label-width="110px" :disabled="disabled" size="small">
          <el-row :gutter="12">
            <el-col :span="8"><el-form-item label="设备标识"><el-input v-model="dev.DeviceKey" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="额定功率(kW)"><el-input-number v-model="dev.ratedPower" :min="0" style="width:100%" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="Slave ID"><el-input-number v-model="dev.slave_id" :min="1" :max="247" style="width:100%" /></el-form-item></el-col>
          </el-row>
          <el-row :gutter="12">
            <el-col :span="8"><el-form-item label="出力模式"><el-select v-model="dev.mode" style="width:100%"><el-option :value="0" label="CSV曲线回放" /><el-option :value="1" label="随机波动" /><el-option :value="2" label="EnOS实时回放" /></el-select></el-form-item></el-col>
            <el-col :span="8" v-if="dev.mode === 0"><el-form-item label="CSV文件"><el-select v-model="dev.csv_file" style="width:100%" allow-create filterable><el-option v-for="f in curveFiles" :key="f" :value="f" :label="f" /></el-select></el-form-item></el-col>
          </el-row>
          <el-row :gutter="12" v-if="dev.mode === 2">
            <el-col :span="8"><el-form-item label="EnOS项目"><el-select v-model="dev.enos_project_id" placeholder="选择项目" style="width:100%" @change="onEnOSProjectChange(dev)"><el-option v-for="p in enosProjects" :key="p.id" :value="p.id" :label="p.name" /></el-select></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="EnOS测点"><el-select v-model="dev.enos_point_id" placeholder="选择测点" style="width:100%" :disabled="!dev.enos_project_id"><el-option v-for="pt in (enosPoints[dev.enos_project_id] || [])" :key="pt.id" :value="pt.id" :label="pt.name" /></el-select></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="输出模式"><el-select v-model="dev.enos_output_mode" style="width:100%"><el-option value="direct" label="直接写入" /><el-option value="min_with_target" label="与目标取小" /><el-option value="max_with_target" label="与目标取大" /></el-select></el-form-item></el-col>
          </el-row>
          <el-row :gutter="12" v-if="dev.mode === 2 && dev.enos_output_mode !== 'direct'">
            <el-col :span="8"><el-form-item label="目标测点"><el-input-number v-model="dev.enos_target_ioa" :min="0" style="width:100%" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="初始值(kW)"><el-input-number v-model="dev.enos_init_value" style="width:100%" /></el-form-item></el-col>
          </el-row>
          <el-row :gutter="12">
            <el-col :span="8"><el-form-item label="线损(%)"><el-input-number v-model="dev.lineLoss" :min="0" :max="20" :step="0.5" :precision="1" style="width:100%" /></el-form-item></el-col>
          </el-row>
        </el-form>
        <!-- Meter -->
        <el-form v-if="devType.key === 'Meter'" label-width="110px" :disabled="disabled" size="small">
          <el-row :gutter="12">
            <el-col :span="8"><el-form-item label="设备标识"><el-input v-model="dev.DeviceKey" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="Slave ID"><el-input-number v-model="dev.slave_id" :min="1" :max="247" style="width:100%" /></el-form-item></el-col>
            <el-col :span="8"><el-form-item label="线损(%)"><el-input-number v-model="dev.lineLoss" :min="0" :max="20" :step="0.5" :precision="1" style="width:100%" /></el-form-item></el-col>
          </el-row>
        </el-form>
      </div>
    </el-card>

    <!-- Upload curve -->
    <el-card shadow="never" style="margin-bottom:12px">
      <template #header><span style="font-weight:600">功率曲线管理</span></template>
      <div style="display:flex;align-items:center;gap:12px;flex-wrap:wrap">
        <span style="font-size:13px;color:#6b7280">已有曲线: {{ curveFiles.length > 0 ? curveFiles.join(', ') : '无' }}</span>
        <el-upload :auto-upload="false" :show-file-list="false" accept=".csv" :on-change="onCurveFile" :disabled="disabled">
          <el-button size="small" type="primary" :disabled="disabled">上传CSV曲线</el-button>
        </el-upload>
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref, watch, onMounted } from 'vue'
import axios from 'axios'

const props = defineProps<{
  config: any
  disabled: boolean
  saving: boolean
  curveFiles: string[]
}>()

const emit = defineEmits<{
  (e: 'save', config: any): void
  (e: 'upload-curve', file: File): void
}>()

const deviceTypes = [
  { key: 'Meter', label: '电表', icon: '⚡' },
  { key: 'PV', label: '光伏', icon: '☀️' },
  { key: 'BESS', label: '储能', icon: '🔋' },
  { key: 'EV', label: '充电桩', icon: '🔌' },
  { key: 'Load', label: '负荷', icon: '💡' },
  { key: 'Wind', label: '风机', icon: '🌬️' },
]

const localConfig = ref<any>({ start_time: '08:00', Devices: [] })

// EnOS projects and points
const enosProjects = ref<any[]>([])
const enosPoints = ref<Record<string, any[]>>({})

// Load EnOS projects on mount
onMounted(async () => {
  try {
    const resp = await axios.get('/api/v1/enos/projects')
    enosProjects.value = resp.data?.projects || []
  } catch (e) {
    console.warn('Failed to load EnOS projects:', e)
  }
})

// Load points when project changes
async function onEnOSProjectChange(dev: any) {
  dev.enos_point_id = '' // Reset point selection
  if (!dev.enos_project_id) return
  
  if (!enosPoints.value[dev.enos_project_id]) {
    try {
      const resp = await axios.get(`/api/v1/enos/projects/${dev.enos_project_id}`)
      enosPoints.value[dev.enos_project_id] = resp.data?.points || []
    } catch (e) {
      console.warn('Failed to load EnOS points:', e)
      enosPoints.value[dev.enos_project_id] = []
    }
  }
}

watch(() => props.config, (val) => {
  if (val && val.Devices && val.Devices.length > 0) {
    localConfig.value = JSON.parse(JSON.stringify(val))
  }
  // Ensure exactly one Meter always exists
  ensureMeter()
}, { immediate: true, deep: true })

function ensureMeter() {
  const devices = localConfig.value.Devices || []
  let hasMeter = false
  for (const group of devices) {
    if (group['Meter'] && group['Meter'].length > 0) { hasMeter = true; break }
  }
  if (!hasMeter) {
    // Add default Meter at the beginning
    devices.unshift({ Meter: [{ DeviceKey: 'Meter_01', slave_id: nextSlaveId() }] })
    localConfig.value.Devices = devices
  }
}

function getDevices(type: string): any[] {
  for (const group of localConfig.value.Devices || []) {
    if (group[type]) return group[type]
  }
  return []
}

function addDevice(type: string) {
  let found = false
  for (const group of localConfig.value.Devices || []) {
    if (group[type]) { group[type].push(createDefault(type)); found = true; break }
  }
  if (!found) {
    if (!localConfig.value.Devices) localConfig.value.Devices = []
    localConfig.value.Devices.push({ [type]: [createDefault(type)] })
  }
}

function removeDevice(type: string, idx: number) {
  for (const group of localConfig.value.Devices || []) {
    if (group[type]) { group[type].splice(idx, 1); break }
  }
}

function createDefault(type: string): any {
  const nextId = getDevices(type).length + 1
  switch (type) {
    case 'Meter': return { DeviceKey: `Meter_${String(nextId).padStart(2,'0')}`, slave_id: nextSlaveId(), lineLoss: 2 }
    case 'PV': return { DeviceKey: `PV_${String(nextId).padStart(2,'0')}`, ratedPower: 100, mode: 1, csv_file: '', slave_id: nextSlaveId(), lineLoss: 2 }
    case 'BESS': return { DeviceKey: `BESS_${String(nextId).padStart(2,'0')}`, ratedCapacity: 200, maxChargePower: 100, maxDischargePower: 100, socMax: 100, socMin: 0, initial_soc: 0.5, voltage_nominal: 48, resistance: 0.01, chargeEfficiency: 95, dischargeEfficiency: 95, slave_id: nextSlaveId(), lineLoss: 2 }
    case 'EV': return { DeviceKey: `EV_${String(nextId).padStart(2,'0')}`, 'PUB_CONN.RatedPW': 22, 'PUB_CONN.MinChargePW': 0, charge_factor: 1.0, charge_schedule: [{ start: '08:00', stop: '10:00' }], charger_type: 'AC', power_factor: 0.95, phase_mode: 3, voltage: 220, slave_id: nextSlaveId(), lineLoss: 2 }
    case 'Load': return { DeviceKey: `LOAD_${String(nextId).padStart(3,'0')}`, base_power: 50, mode: 0, csv_file: 'load_curve.csv', slave_id: nextSlaveId(), lineLoss: 2 }
    case 'Wind': return { DeviceKey: `WT_${String(nextId).padStart(2,'0')}`, ratedPower: 2000, mode: 1, slave_id: nextSlaveId(), lineLoss: 2 }
    default: return {}
  }
}

function nextSlaveId(): number {
  const used = new Set<number>()
  for (const group of localConfig.value.Devices || []) {
    for (const devList of Object.values(group) as any[]) {
      for (const dev of devList) { if (dev.slave_id) used.add(dev.slave_id) }
    }
  }
  for (let i = 1; i <= 247; i++) { if (!used.has(i)) return i }
  return 1
}

function addSchedule(dev: any) {
  if (!dev.charge_schedule) dev.charge_schedule = []
  dev.charge_schedule.push({ start: '08:00', stop: '10:00' })
}

function onCurveFile(uploadFile: any) {
  if (uploadFile?.raw) emit('upload-curve', uploadFile.raw)
}

function handleSave() { emit('save', localConfig.value) }
</script>

<style scoped>
.device-form-card { border: 1px solid #e5e7eb; border-radius: 8px; padding: 12px; margin-bottom: 10px; }
.device-form-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 8px; padding-bottom: 8px; border-bottom: 1px solid #f3f4f6; }
</style>
