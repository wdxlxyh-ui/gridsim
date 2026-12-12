<template>
  <div class="enos-config-page">
    <el-card class="status-card">
      <template #header>
        <div class="card-header">
          <span>EnOS 回放状态</span>
          <div class="header-actions">
            <el-button 
              type="success" 
              :disabled="status.running" 
              :loading="starting"
              @click="handleStart"
            >
              启动
            </el-button>
            <el-button 
              type="danger" 
              :disabled="!status.running" 
              :loading="stopping"
              @click="handleStop"
            >
              停止
            </el-button>
            <el-button @click="refreshStatus">
              刷新
            </el-button>
          </div>
        </div>
      </template>
      
      <el-descriptions :column="2" border>
        <el-descriptions-item label="状态">
          <el-tag :type="status.running ? 'success' : 'info'">
            {{ status.running ? '运行中' : '已停止' }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="已初始化">
          <el-tag :type="status.initialized ? 'success' : 'warning'">
            {{ status.initialized ? '是' : '否' }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="最近拉取">
          {{ status.last_fetch_ok ? '成功' : status.last_fetch_ok === false ? '失败' : '-' }}
        </el-descriptions-item>
        <el-descriptions-item label="拉取时间">
          {{ status.last_fetch_time || '-' }}
        </el-descriptions-item>
      </el-descriptions>

      <div v-if="status.connection" style="margin-top: 16px">
        <el-divider content-position="left">连接信息</el-divider>
        <el-descriptions :column="2" border>
          <el-descriptions-item label="站点代码">{{ status.connection.code }}</el-descriptions-item>
          <el-descriptions-item label="API地址">{{ status.connection.apigw_address }}</el-descriptions-item>
          <el-descriptions-item label="组织ID">{{ status.connection.org_id }}</el-descriptions-item>
        </el-descriptions>
      </div>

      <div v-if="status.cache_stats && Object.keys(status.cache_stats).length > 0" style="margin-top: 16px">
        <el-divider content-position="left">缓存统计</el-divider>
        <el-table :data="cacheStatsArray" border size="small">
          <el-table-column prop="key" label="资产.测点" />
          <el-table-column prop="count" label="数据点数" width="100" />
          <el-table-column prop="earliest" label="最早时间" width="100" />
          <el-table-column prop="latest" label="最新时间" width="100" />
          <el-table-column prop="last_value" label="最新值" width="120" />
        </el-table>
      </div>
    </el-card>

    <el-card style="margin-top: 16px">
      <template #header>
        <div class="card-header">
          <span>配置</span>
          <el-button type="primary" @click="handleSaveConfig" :loading="saving">
            保存配置
          </el-button>
        </div>
      </template>

      <el-tabs v-model="activeTab">
        <el-tab-pane label="连接配置" name="connection">
          <el-form label-width="120px" :model="connectionForm">
            <el-form-item label="站点代码">
              <el-input v-model="connectionForm.code" placeholder="如: baotou_fe1" />
            </el-form-item>
            <el-form-item label="API地址">
              <el-input v-model="connectionForm.apigw_address" placeholder="如: ag-cn5.envisioniot.com" />
            </el-form-item>
            <el-form-item label="Access Key">
              <el-input v-model="connectionForm.access_key" placeholder="EnOS Access Key" />
            </el-form-item>
            <el-form-item label="Secret Key">
              <el-input 
                v-model="connectionForm.secret_key" 
                type="password" 
                placeholder="EnOS Secret Key"
                show-password
              />
            </el-form-item>
            <el-form-item label="组织ID">
              <el-input v-model="connectionForm.org_id" placeholder="EnOS Organization ID" />
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane label="回放配置" name="replay">
          <el-form label-width="120px" :model="replayForm">
            <el-form-item label="启用">
              <el-switch v-model="replayForm.enabled" />
            </el-form-item>
            <el-form-item label="拉取间隔(秒)">
              <el-input-number v-model="replayForm.fetch_interval_sec" :min="10" :max="300" />
            </el-form-item>
            <el-form-item label="回溯时长(秒)">
              <el-input-number v-model="replayForm.lookback_sec" :min="60" :max="600" />
            </el-form-item>
            <el-form-item label="延迟(秒)">
              <el-input-number v-model="replayForm.delay_sec" :min="0" :max="120" />
            </el-form-item>
            <el-form-item label="目标滞后(秒)">
              <el-input-number v-model="replayForm.target_lag_sec" :min="30" :max="300" />
            </el-form-item>
            <el-form-item label="回放起始时间">
              <el-input 
                v-model="replayForm.replay_start_time" 
                placeholder="留空为实时模式，或填 YYYY-MM-DD HH:MM:SS"
              />
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane label="订阅配置" name="subscriptions">
          <div style="margin-bottom: 16px">
            <el-button type="primary" size="small" @click="addSubscription">添加资产订阅</el-button>
          </div>
          <el-table :data="replayForm.subscriptions" border>
            <el-table-column label="资产ID" min-width="150">
              <template #default="{ row }">
                <el-input v-model="row.asset_id" placeholder="如: KkQMfuGv" />
              </template>
            </el-table-column>
            <el-table-column label="测点ID" min-width="250">
              <template #default="{ row }">
                <el-select 
                  v-model="row.point_ids" 
                  multiple 
                  filterable 
                  allow-create
                  placeholder="输入或选择测点ID"
                  style="width: 100%"
                >
                  <el-option 
                    v-for="p in commonPoints" 
                    :key="p" 
                    :label="p" 
                    :value="p"
                  />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="80">
              <template #default="{ $index }">
                <el-button type="danger" size="small" @click="removeSubscription($index)">
                  删除
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>
      </el-tabs>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import {
  getEnOSStatus,
  startEnOSProvider,
  stopEnOSProvider,
  getEnOSConfig,
  saveEnOSConfig,
  type EnOSStatus,
  type EnOSConnectionConfig,
  type EnOSReplayConfig,
  type AssetSubscription,
} from '@/api/enos'

const status = ref<EnOSStatus>({
  initialized: false,
  running: false,
})

const starting = ref(false)
const stopping = ref(false)
const saving = ref(false)
const activeTab = ref('connection')

const connectionForm = ref<EnOSConnectionConfig>({
  code: '',
  apigw_address: 'ag-cn5.envisioniot.com',
  access_key: '',
  secret_key: '',
  org_id: '',
})

const replayForm = ref<EnOSReplayConfig>({
  enabled: true,
  fetch_interval_sec: 60,
  lookback_sec: 120,
  delay_sec: 30,
  target_lag_sec: 120,
  replay_start_time: '',
  subscriptions: [],
})

const commonPoints = [
  'WGEN.GenActivePW',
  'WNAC.TheoryActivePW',
  'METER.ActivePW',
  'LD.ActivePW',
  'BS.ActivePW',
  'BS.Soc',
  'GT.GenActivePW',
  'FF.ActivePW',
]

const cacheStatsArray = computed(() => {
  if (!status.value.cache_stats) return []
  return Object.entries(status.value.cache_stats).map(([key, val]) => ({
    key,
    ...val,
  }))
})

async function refreshStatus() {
  try {
    status.value = await getEnOSStatus()
  } catch (e: any) {
    ElMessage.error('获取状态失败: ' + (e.message || '未知错误'))
  }
}

async function handleStart() {
  starting.value = true
  try {
    const res = await startEnOSProvider()
    ElMessage.success(res.message || '启动成功')
    await refreshStatus()
  } catch (e: any) {
    ElMessage.error('启动失败: ' + (e.response?.data?.error || e.message))
  } finally {
    starting.value = false
  }
}

async function handleStop() {
  stopping.value = true
  try {
    const res = await stopEnOSProvider()
    ElMessage.success(res.message || '停止成功')
    await refreshStatus()
  } catch (e: any) {
    ElMessage.error('停止失败: ' + (e.response?.data?.error || e.message))
  } finally {
    stopping.value = false
  }
}

async function loadConfig() {
  try {
    const config = await getEnOSConfig()
    if (config.connection) {
      connectionForm.value = { ...connectionForm.value, ...config.connection }
    }
    if (config.replay) {
      replayForm.value = { ...replayForm.value, ...config.replay }
    }
  } catch (e: any) {
    // 配置文件不存在时忽略
    console.log('Config not loaded:', e.message)
  }
}

async function handleSaveConfig() {
  saving.value = true
  try {
    await saveEnOSConfig({
      connection: connectionForm.value,
      replay: replayForm.value,
    })
    ElMessage.success('配置已保存。启动 Provider 以应用更改。')
  } catch (e: any) {
    ElMessage.error('保存失败: ' + (e.response?.data?.error || e.message))
  } finally {
    saving.value = false
  }
}

function addSubscription() {
  replayForm.value.subscriptions.push({
    asset_id: '',
    point_ids: [],
  })
}

function removeSubscription(index: number) {
  replayForm.value.subscriptions.splice(index, 1)
}

onMounted(() => {
  refreshStatus()
  loadConfig()
})
</script>

<style scoped>
.enos-config-page {
  padding: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.header-actions {
  display: flex;
  gap: 8px;
}

.status-card {
  margin-bottom: 16px;
}
</style>
