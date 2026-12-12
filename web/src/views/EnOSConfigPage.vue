<template>
  <div class="enos-page">
    <div class="page-header">
      <div>
        <h2>EnOS 项目</h2>
        <p class="sub">每个项目对应一个 EnOS OU 连接和一张测点清单。实例的 EnOS 策略只需选择项目和测点。</p>
      </div>
      <el-button type="primary" @click="openCreate">新建项目</el-button>
    </div>

    <el-empty v-if="!loading && projects.length === 0" description="还没有 EnOS 项目，点击「新建项目」添加" />

    <el-row :gutter="16">
      <el-col v-for="p in projects" :key="p.id" :xs="24" :sm="12" :lg="8">
        <el-card class="project-card" shadow="hover">
          <template #header>
            <div class="card-title">
              <span class="name">{{ p.name }}</span>
              <el-tag size="small" type="info">{{ p.points.length }} 个测点</el-tag>
            </div>
          </template>
          <el-descriptions :column="1" size="small" border>
            <el-descriptions-item label="API 地址">{{ p.connection.apigw_address }}</el-descriptions-item>
            <el-descriptions-item label="OU / orgId">{{ p.connection.org_id }}</el-descriptions-item>
            <el-descriptions-item label="Access Key">{{ p.connection.access_key }}</el-descriptions-item>
            <el-descriptions-item label="Secret Key">
              {{ p.connection.has_secret ? p.connection.secret_key_hint : '未设置' }}
            </el-descriptions-item>
          </el-descriptions>
          <div class="card-actions">
            <el-button size="small" :loading="testingProject === p.id" @click="checkConnection(p)">测试连接</el-button>
            <el-button size="small" @click="openEdit(p)">编辑</el-button>
            <el-button size="small" type="danger" plain @click="removeProject(p)">删除</el-button>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <el-card class="feeds-card" shadow="never">
      <template #header>
        <div class="card-title">
          <span>运行中的数据通道（{{ feeds.length }}）</span>
          <el-button size="small" :loading="feedsLoading" @click="refreshFeeds">刷新</el-button>
        </div>
      </template>
      <p class="sub">通道由实例的 EnOS 策略按需启动，策略停用一段时间后自动关闭，不需要单独启动。</p>
      <el-table :data="feeds" size="small" border empty-text="当前没有运行中的数据通道">
        <el-table-column label="项目" min-width="120">
          <template #default="{ row }">{{ projectName(row.project_id) }}</template>
        </el-table-column>
        <el-table-column label="资产 / 测点" min-width="240">
          <template #default="{ row }">{{ row.asset_id }} / {{ row.point_id }}</template>
        </el-table-column>
        <el-table-column label="模式" width="90">
          <template #default="{ row }">
            <el-tag size="small" :type="row.mode === 'realtime' ? 'success' : 'warning'">
              {{ row.mode === 'realtime' ? '实时跟随' : '历史回放' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="已加载到" min-width="160">
          <template #default="{ row }">{{ formatMs(row.loaded_until_ms) }}</template>
        </el-table-column>
        <el-table-column prop="samples" label="样本数" width="90" />
        <el-table-column label="状态" min-width="160">
          <template #default="{ row }">
            <el-tag v-if="row.last_error" type="danger" size="small">{{ row.last_error }}</el-tag>
            <el-tag v-else-if="row.complete" type="info" size="small">已加载完成</el-tag>
            <el-tag v-else type="success" size="small">正常</el-tag>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 新建 / 编辑项目 -->
    <el-dialog v-model="dialogVisible" :title="editingId ? '编辑 EnOS 项目' : '新建 EnOS 项目'" width="960px" :close-on-click-modal="false">
      <el-tabs v-model="activeTab">
        <el-tab-pane label="连接信息" name="connection">
          <el-form label-width="120px" :model="form" class="conn-form">
            <el-form-item label="项目名称" required>
              <el-input v-model="form.name" maxlength="64" show-word-limit placeholder="如：赤峰风电场" />
            </el-form-item>
            <el-form-item label="API 地址" required>
              <el-input v-model="form.apigw_address" placeholder="ag-cn5.envisioniot.com（只填主机名）" />
            </el-form-item>
            <el-form-item label="OU / orgId" required>
              <el-input v-model="form.org_id" placeholder="EnOS 组织 ID" />
            </el-form-item>
            <el-form-item label="Access Key" required>
              <el-input v-model="form.access_key" placeholder="EnOS Access Key" />
            </el-form-item>
            <el-form-item label="Secret Key" :required="!editingHasSecret">
              <el-input
                v-model="form.secret_key"
                type="password"
                show-password
                :placeholder="editingHasSecret ? `已保存（${editingHint}），留空则不修改` : 'EnOS Secret Key'"
              />
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane label="测点清单" name="points">
          <div class="points-toolbar">
            <el-button size="small" type="primary" @click="addPoint">添加测点</el-button>
            <span class="sub">测点保存前可以点「测试」，会用已保存的连接拉取最近 10 分钟的真实数据。</span>
          </div>
          <el-table :data="form.points" border size="small" max-height="360">
            <el-table-column label="名称" min-width="130">
              <template #default="{ row }"><el-input v-model="row.name" placeholder="如：风机有功" /></template>
            </el-table-column>
            <el-table-column label="资产 ID" min-width="130">
              <template #default="{ row }"><el-input v-model="row.asset_id" placeholder="如：8nspkDLk" /></template>
            </el-table-column>
            <el-table-column label="测点 ID" min-width="190">
              <template #default="{ row }"><el-input v-model="row.point_id" placeholder="如：RTU.HPPC_Wind_TheoryPW" /></template>
            </el-table-column>
            <el-table-column label="单位" width="90">
              <template #default="{ row }"><el-input v-model="row.unit" placeholder="kW" /></template>
            </el-table-column>
            <el-table-column label="操作" width="150" fixed="right">
              <template #default="{ row, $index }">
                <el-button size="small" :loading="testingPointKey === rowKey(row)" @click="testPoint(row)">测试</el-button>
                <el-button size="small" type="danger" plain @click="form.points.splice($index, 1)">删除</el-button>
              </template>
            </el-table-column>
          </el-table>

          <div v-if="pointResult" class="point-result">
            <el-alert
              :type="pointResult.count > 0 ? 'success' : 'warning'"
              :closable="false"
              show-icon
              :title="pointResult.title"
            />
            <el-table v-if="pointResult.samples.length" :data="pointResult.samples" size="small" border max-height="240" class="result-table">
              <el-table-column prop="localtime" label="时间（东八区）" min-width="170" />
              <el-table-column prop="value" label="数值" min-width="120" />
            </el-table>
          </div>
        </el-tab-pane>
      </el-tabs>

      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveProject">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onBeforeUnmount } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  listEnOSProjects,
  createEnOSProject,
  updateEnOSProject,
  deleteEnOSProject,
  testEnOSConnection,
  testEnOSPoint,
  listEnOSFeeds,
  type EnOSProject,
  type EnOSPoint,
  type EnOSFeed,
  type EnOSPointTestResult,
} from '@/api/enos'

interface EditForm {
  name: string
  apigw_address: string
  org_id: string
  access_key: string
  secret_key: string
  points: EnOSPoint[]
}

const DEFAULT_ADDRESS = 'ag-cn5.envisioniot.com'

const projects = ref<EnOSProject[]>([])
const loading = ref(false)
const feeds = ref<EnOSFeed[]>([])
const feedsLoading = ref(false)
const testingProject = ref('')
const testingPointKey = ref('')
const saving = ref(false)

const dialogVisible = ref(false)
const activeTab = ref('connection')
const editingId = ref('')
const editingHasSecret = ref(false)
const editingHint = ref('')

const form = reactive<EditForm>(emptyForm())
const pointResult = ref<(EnOSPointTestResult & { title: string }) | null>(null)

let feedTimer: number | undefined

function emptyForm(): EditForm {
  return {
    name: '',
    apigw_address: DEFAULT_ADDRESS,
    org_id: '',
    access_key: '',
    secret_key: '',
    points: [],
  }
}

const projectNames = computed(() => {
  const m: Record<string, string> = {}
  projects.value.forEach((p) => (m[p.id] = p.name))
  return m
})

function projectName(id: string): string {
  return projectNames.value[id] || id
}

function formatMs(ms: number): string {
  if (!ms) return '-'
  const d = new Date(ms + 8 * 3600 * 1000)
  return d.toISOString().replace('T', ' ').slice(0, 19) + '（东八区）'
}

function errorText(e: any): string {
  return e?.response?.data?.error || e?.message || '未知错误'
}

function rowKey(row: EnOSPoint): string {
  return row.id || `${row.asset_id}|${row.point_id}`
}

async function loadProjects() {
  loading.value = true
  try {
    projects.value = await listEnOSProjects()
  } catch (e: any) {
    ElMessage.error('加载项目失败: ' + errorText(e))
  } finally {
    loading.value = false
  }
}

async function refreshFeeds() {
  feedsLoading.value = true
  try {
    const res = await listEnOSFeeds()
    feeds.value = res.feeds
  } catch {
    // 通道列表是辅助信息，失败时保留上一次的结果。
  } finally {
    feedsLoading.value = false
  }
}

function openCreate() {
  Object.assign(form, emptyForm())
  editingId.value = ''
  editingHasSecret.value = false
  editingHint.value = ''
  pointResult.value = null
  activeTab.value = 'connection'
  dialogVisible.value = true
}

function openEdit(p: EnOSProject) {
  Object.assign(form, {
    name: p.name,
    apigw_address: p.connection.apigw_address,
    org_id: p.connection.org_id,
    access_key: p.connection.access_key,
    secret_key: '',
    points: p.points.map((pt) => ({ ...pt })),
  })
  editingId.value = p.id
  editingHasSecret.value = p.connection.has_secret
  editingHint.value = p.connection.secret_key_hint
  pointResult.value = null
  activeTab.value = 'connection'
  dialogVisible.value = true
}

function addPoint() {
  form.points.push({ id: '', name: '', asset_id: '', point_id: '', unit: '' })
}

function toInput() {
  return {
    name: form.name,
    connection: {
      apigw_address: form.apigw_address,
      org_id: form.org_id,
      access_key: form.access_key,
      secret_key: form.secret_key,
    },
    points: form.points.map((p) => ({
      id: p.id || '',
      name: p.name,
      asset_id: p.asset_id,
      point_id: p.point_id,
      unit: p.unit,
    })),
  }
}

/** Saves the project and returns its ID. New projects are created, existing ones updated. */
async function persist(): Promise<string> {
  const input = toInput()
  if (editingId.value) {
    const saved = await updateEnOSProject(editingId.value, input)
    applySaved(saved)
    return saved.id
  }
  const created = await createEnOSProject(input)
  editingId.value = created.id
  editingHasSecret.value = created.connection.has_secret
  editingHint.value = created.connection.secret_key_hint
  form.secret_key = ''
  applySaved(created)
  return created.id
}

function applySaved(saved: EnOSProject) {
  form.points = saved.points.map((p) => ({ ...p }))
  editingHasSecret.value = saved.connection.has_secret
  editingHint.value = saved.connection.secret_key_hint
  form.secret_key = ''
}

async function saveProject() {
  if (!form.name.trim()) {
    ElMessage.error('请填写项目名称')
    return
  }
  saving.value = true
  try {
    await persist()
    ElMessage.success('项目已保存')
    dialogVisible.value = false
    await loadProjects()
    await refreshFeeds()
  } catch (e: any) {
    ElMessage.error('保存失败: ' + errorText(e))
  } finally {
    saving.value = false
  }
}

async function checkConnection(p: EnOSProject) {
  testingProject.value = p.id
  try {
    await testEnOSConnection(p.id)
    ElMessage.success(`${p.name}：鉴权通过`)
  } catch (e: any) {
    ElMessage.error(`${p.name}：连接失败: ${errorText(e)}`)
  } finally {
    testingProject.value = ''
  }
}

async function removeProject(p: EnOSProject) {
  try {
    await ElMessageBox.confirm(
      `删除项目「${p.name}」后，引用它的 EnOS 策略会停止输出。确定删除？`,
      '删除确认',
      { type: 'warning', confirmButtonText: '删除', cancelButtonText: '取消' },
    )
  } catch {
    return
  }
  try {
    await deleteEnOSProject(p.id)
    ElMessage.success('已删除')
    await loadProjects()
    await refreshFeeds()
  } catch (e: any) {
    ElMessage.error('删除失败: ' + errorText(e))
  }
}

async function testPoint(row: EnOSPoint) {
  if (!row.asset_id.trim() || !row.point_id.trim()) {
    ElMessage.error('请先填写资产 ID 和测点 ID')
    return
  }
  testingPointKey.value = rowKey(row)
  try {
    // 测试使用已保存的连接。新项目第一次测试时先保存连接信息。
    if (!editingId.value) {
      if (!form.name.trim() || !form.org_id.trim() || !form.access_key.trim() || !form.secret_key.trim()) {
        ElMessage.error('测试前请先填写项目名称和连接信息')
        return
      }
      await persist()
    }
    const res = await testEnOSPoint(editingId.value, row.asset_id.trim(), row.point_id.trim())
    const title = res.count > 0
      ? `${row.name || row.point_id}：最近 10 分钟拉到 ${res.count} 条数据${res.latest ? `，最新 ${res.latest.localtime} = ${res.latest.value}` : ''}`
      : `${row.name || row.point_id}：最近 10 分钟没有数据，请确认资产 ID、测点 ID 和时间`
    pointResult.value = { ...res, title }
  } catch (e: any) {
    ElMessage.error('测试失败: ' + errorText(e))
  } finally {
    testingPointKey.value = ''
  }
}

onMounted(async () => {
  await loadProjects()
  await refreshFeeds()
  feedTimer = window.setInterval(refreshFeeds, 10000)
})

onBeforeUnmount(() => {
  if (feedTimer) window.clearInterval(feedTimer)
})
</script>

<style scoped>
.enos-page {
  padding: 20px;
}
.page-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  margin-bottom: 16px;
}
.page-header h2 {
  margin: 0 0 4px;
}
.sub {
  color: var(--el-text-color-secondary);
  font-size: 13px;
  margin: 0;
}
.project-card {
  margin-bottom: 16px;
}
.card-title {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
}
.card-title .name {
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.card-actions {
  margin-top: 12px;
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}
.feeds-card {
  margin-top: 8px;
}
.conn-form {
  max-width: 640px;
}
.points-toolbar {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 12px;
}
.point-result {
  margin-top: 16px;
}
.result-table {
  margin-top: 12px;
}
</style>
