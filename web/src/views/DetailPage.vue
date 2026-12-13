<template>
  <div>
    <el-card shadow="never" style="margin-bottom: 16px">
      <div style="display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 8px">
        <div style="display: flex; align-items: center; gap: 12px">
          <el-button text @click="goBack" style="font-size: 14px">← 返回</el-button>
          <span style="font-size: 16px; font-weight: 600">实例详情 — {{ instanceName }}</span>
          <el-tag v-if="instanceStatus === 'running'" type="success" size="small">运行中</el-tag>
          <el-tag v-else type="info" size="small">已停止</el-tag>
          <el-tag v-if="isClientMode" type="info" size="small" effect="plain">IEC104 客户端</el-tag>
          <el-tag v-else-if="isModbus" type="success" size="small" effect="plain">Modbus TCP</el-tag>
        </div>
        <div style="display: flex; align-items: center; gap: 8px">
          <el-button v-if="instanceStatus !== 'running' && !isClientMode" size="small" type="warning" @click="pointEditorVisible = true">编辑点表</el-button>
          <el-switch
            v-model="pollingEnabled"
            size="small"
            active-text="刷新"
            inactive-text="停止"
            @change="togglePolling"
          />
          <template v-if="pollingEnabled">
            <span style="font-size: 13px; color: #666">频率:</span>
            <el-select v-model="refreshRate" size="small" style="width: 110px" @change="restartPolling">
              <el-option label="100ms" :value="100" />
              <el-option label="200ms" :value="200" />
              <el-option label="500ms" :value="500" />
              <el-option label="1000ms" :value="1000" />
            </el-select>
          </template>
          <span style="font-size: 12px; color: #999">{{ points.length }} 个测点</span>
        </div>
      </div>
    </el-card>

    <template v-if="instanceStatus === 'running'">
      <el-card shadow="never" v-if="!isClientMode" style="margin-bottom: 16px">
        <div style="display: flex; justify-content: space-between; align-items: center; cursor: user-select: none" @click="csvMultiExpanded = !csvMultiExpanded">
          <div style="display: flex; align-items: center; gap: 10px">
            <span style="font-size: 14px; font-weight: 600">CSV 多测点回放</span>
            <el-tag v-if="csvMultiRunning" type="success" size="small">运行中</el-tag>
            <el-tag v-else type="info" size="small">未启用</el-tag>
          </div>
          <el-icon :style="{ transform: csvMultiExpanded ? 'rotate(180deg)' : '', transition: 'transform .2s' }"><ArrowDown /></el-icon>
        </div>
        <div v-show="csvMultiExpanded" style="margin-top: 16px">
          <el-form label-width="90px" size="small">
            <el-form-item label="CSV文件">
              <div style="display: flex; gap: 8px; align-items: center">
                <el-select v-model="csvMultiForm.csv_file" placeholder="选择已有 CSV 文件" filterable clearable style="width: 200px" @visible-change="loadCSVFileList">
                  <el-option-group v-if="csvInstanceFiles.length > 0" label="实例文件">
                    <el-option v-for="f in csvInstanceFiles" :key="f.name" :label="f.name" :value="f.name">
                      <span>{{ f.name }}</span>
                      <span style="color: #909399; font-size: 11px; float: right">{{ formatFileSize(f.size) }}</span>
                    </el-option>
                  </el-option-group>
                  <el-option-group v-if="csvSharedFiles.length > 0" label="共享文件">
                    <el-option v-for="f in csvSharedFiles" :key="f.name" :label="f.name" :value="f.name">
                      <span>{{ f.name }}</span>
                      <span style="color: #909399; font-size: 11px; float: right">{{ formatFileSize(f.size) }}</span>
                    </el-option>
                  </el-option-group>
                </el-select>
                <el-button size="small" type="success" @click="loadCSVMappings" :disabled="!csvMultiForm.csv_file || csvUploading">加载映射</el-button>
                <el-button size="small" @click="triggerCsvMultiUpload" :disabled="csvUploading">上传</el-button>
                <input ref="csvMultiUploadRef" type="file" accept=".csv" style="display: none" @change="uploadCsvMultiFile" />
                <span v-if="csvMultiFileLoaded" style="font-size: 12px; color: #10b981">✓ 已加载 {{ csvMultiColCount }} 列</span>
              </div>
            </el-form-item>
            <el-form-item label="时间格式">
              <el-radio-group v-model="csvMultiForm.time_format">
                <el-radio value="relative">相对时间</el-radio>
                <el-radio value="absolute">绝对时刻 (hh:mm:ss)</el-radio>
              </el-radio-group>
            </el-form-item>
            <el-form-item label="时间单位" v-if="csvMultiForm.time_format === 'relative'">
              <el-radio-group v-model="csvMultiForm.time_unit">
                <el-radio value="ms">毫秒</el-radio>
                <el-radio value="s">秒</el-radio>
              </el-radio-group>
            </el-form-item>
            <el-form-item label="循环播放">
              <el-switch v-model="csvMultiForm.csv_loop" active-text="循环" inactive-text="播一次" style="--el-switch-on-color: #10b981" />
              <span style="font-size: 12px; color: #909399; margin-left: 8px">{{ csvMultiForm.csv_loop ? '播完后从头继续' : '播完后保持最后一个值' }}</span>
            </el-form-item>
            <el-form-item label="列映射">
              <!-- Visual column mapping table -->
              <div style="display: flex; flex-direction: column; gap: 6px; width: 100%">
                <!-- CSV preview header -->
                <div v-if="csvMultiColCount > 0" style="display: flex; gap: 4px; margin-bottom: 4px; overflow-x: auto; padding: 4px 0">
                  <div v-for="(col, idx) in csvMultiColNames.slice(0, csvMultiColCount)" :key="idx"
                    style="flex-shrink: 0; width: 100px; text-align: center; font-size: 11px; font-family: 'JetBrains Mono', monospace; color: #3b82f6; background: rgba(59,130,246,.1); padding: 3px 6px; border-radius: 4px; border: 1px solid rgba(59,130,246,.2); white-space: nowrap; overflow: hidden; text-overflow: ellipsis"
                    :title="col">
                    <span style="font-weight: 600">{{ col }}</span>
                  </div>
                </div>
                <!-- Mapping rows (drag-reorderable) -->
                <div
                  v-for="(m, idx) in csvMultiMappings" :key="m.column"
                  class="csv-mapping-row"
                  :class="{ 'drag-over': dragOverIdx === idx }"
                  draggable="true"
                  @dragstart="onDragStart(idx, $event)"
                  @dragover.prevent="onDragOver(idx)"
                  @dragleave="onDragLeave"
                  @drop="onDrop(idx)"
                >
                  <!-- Drag handle -->
                  <span class="drag-handle" title="拖拽排序">⠿</span>
                  <!-- Source column badge -->
                  <span
                    class="csv-col-badge"
                    :title="csvMultiColNames[m.column - 1] || 'Value' + m.column">
                    {{ csvMultiColNames[m.column - 1] || 'Value' + m.column }}
                  </span>
                  <!-- Arrow indicator -->
                  <span style="color: #c0c4cc; flex-shrink: 0; font-size: 16px">→</span>
                  <!-- Target IOA select -->
                  <el-select v-model="m.ioa" placeholder="选择目标测点" filterable clearable style="flex: 1; min-width: 0">
                    <el-option v-for="p in points" :key="p.ioa" :label="`${p.name} (IOA:${p.ioa})`" :value="p.ioa">
                      <span style="font-weight: 500">{{ p.name }}</span>
                      <span style="color: #909399; font-size: 11px; margin-left: 4px">IOA:{{ p.ioa }}</span>
                      <el-tag v-if="p.point_type" size="small" effect="plain" style="margin-left: 4px">{{ p.point_type }}</el-tag>
                    </el-option>
                  </el-select>
                  <!-- Match status -->
                  <span v-if="isMappedCSVIOA(m.ioa)" style="color: #10b981; flex-shrink: 0; font-size: 16px" title="已映射">✓</span>
                  <!-- Remove button -->
                  <el-button size="small" text type="danger" @click="removeCsvMapping(idx)" title="移除此列映射">✕</el-button>
                </div>
                <el-button size="small" type="primary" @click="addCsvMultiMapping" :disabled="csvMultiMappings.length >= csvMultiColCount || csvMultiMappings.length >= 10" plain>+ 添加映射列</el-button>
              </div>
              <!-- Mapping summary -->
              <div v-if="csvMultiMappings.length > 0" style="font-size: 11px; color: #909399; margin-top: 4px">
                已映射 {{ csvMultiMappings.filter(m => isMappedCSVIOA(m.ioa)).length }}/{{ csvMultiMappings.length }} 列
              </div>
            </el-form-item>
            <el-form-item>
              <div style="display: flex; gap: 8px">
                <el-button type="primary" size="small" @click="saveCsvMultiConfig" :disabled="!csvMultiForm.csv_file">保存并启用</el-button>
                <el-button type="danger" size="small" @click="stopCsvMultiConfig" :disabled="!csvMultiRunning">停止</el-button>
              </div>
            </el-form-item>
          </el-form>
        </div>
      </el-card>

      <!-- Client mode: connection status -->
      <client-status-card
        v-if="isClientMode"
        :connection-status="connectionStatus"
        :remote-addr="clientRemoteAddr"
        :remote-port="clientRemotePort"
        :stats="instanceStats"
        @refresh="loadInstanceState"
      />

      <!-- Client mode: CommandPanel -->
      <command-panel
        :points="points"
        :instance-id="instanceId"
        :visible="isClientMode && points.length > 0"
        :client-config="clientConfigData"
        @command-sent="onCommandSent"
      />

      <el-card shadow="never" style="margin-bottom: 16px">
        <div class="toolbar">
          <!-- Type filter chips: hide for client mode -->
          <template v-if="!isClientMode">
          <div class="type-filters">
            <span style="font-size: 13px; color: #666; font-weight: 500; margin-right: 8px">过滤：</span>
            <el-tag
              :type="typeFilter === '' ? 'primary' : 'info'"
              size="small"
              effect="plain"
              style="cursor:pointer"
              @click="typeFilter = ''"
            >全部</el-tag>
            <el-tag
              v-for="t in pointTypes" :key="t"
              :type="typeFilter === t ? pointTagType(t) : 'info'"
              size="small"
              effect="plain"
              style="cursor:pointer"
              @click="typeFilter = t"
            >{{ typeLabel(t) }}</el-tag>
          </div>
          <el-divider direction="vertical" />
          </template>
          <template v-if="!isClientMode">
          <span style="font-size: 13px; color: #666; font-weight: 500">批量操作：</span>
          <el-button size="small" @click="openBatchModal">批量配置</el-button>
          <el-button size="small" @click="addSelectedToTrend" :disabled="Object.keys(selectedIoas).length === 0">
            📈 添加到趋势
          </el-button>
          <el-divider direction="vertical" />
          <el-button size="small" @click="exportAutoConfig">导出配置</el-button>
          <el-button size="small" @click="triggerImport">导入配置</el-button>
          <input ref="importInputRef" type="file" accept=".csv" style="display: none" @change="importAutoConfig" />
          <el-divider direction="vertical" />
          <el-button size="small" type="primary" @click="exportCSVData">导出 CSV 数据</el-button>
          <span style="font-size: 12px; color: #999; margin-left: auto" id="selectedCount">已选 {{ Object.keys(selectedIoas).length }} 个测点</span>
          </template>
        </div>
      </el-card>

      <el-card shadow="never">
        <el-table :data="filteredPoints" style="width: 100%" size="small" @selection-change="onSelectionChange" max-height="calc(100vh - 320px)">
          <el-table-column type="selection" width="40" />
          <el-table-column prop="ioa" label="信息体地址" width="90" />
          <el-table-column prop="name" label="测点名称" min-width="120" />
          <el-table-column label="测点类型" width="90">
            <template #default="{ row }">
              <el-tag :type="tagType(row.point_type)" size="small" effect="plain">
                {{ typeLabel(row.point_type) }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column v-if="isModbus" label="功能码" width="80">
            <template #default="{ row }">
              <el-tag size="small" type="danger" effect="plain">{{ row.function_code || '-' }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column v-if="isModbus" label="寄存器地址" width="110">
            <template #default="{ row }">
              <span style="font-size:12px">{{ row.register_address ?? '-' }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="isModbus" label="字节序" width="80">
            <template #default="{ row }">
              <span style="font-size:12px">{{ row.byte_order || 'ABCD' }}</span>
            </template>
          </el-table-column>
          <el-table-column label="实时值" width="110">
            <template #default="{ row }">
              <span style="font-weight: 600; font-size: 14px">
                {{ displayValue(row) }}
              </span>
            </template>
          </el-table-column>
          <el-table-column label="品质描述(QDS)" width="130">
            <template #default="{ row }">
              <el-popover trigger="click" :width="240" popper-style="padding: 12px">
                <template #reference>
                  <div style="display: flex; gap: 3px; flex-wrap: wrap; cursor: pointer; min-height: 24px; align-items: center">
                    <template v-if="hasQDSFlags(row)">
                      <el-tag v-if="row.qds?.invalid" size="small" type="danger" effect="dark" style="font-size: 10px; padding: 0 4px; height: 20px; line-height: 20px">无效</el-tag>
                      <el-tag v-if="row.qds?.not_topical" size="small" type="warning" effect="dark" style="font-size: 10px; padding: 0 4px; height: 20px; line-height: 20px">非当前</el-tag>
                      <el-tag v-if="row.qds?.substituted" size="small" type="warning" effect="plain" style="font-size: 10px; padding: 0 4px; height: 20px; line-height: 20px">替代</el-tag>
                      <el-tag v-if="row.qds?.overflow" size="small" type="danger" effect="plain" style="font-size: 10px; padding: 0 4px; height: 20px; line-height: 20px">溢出</el-tag>
                      <el-tag v-if="row.qds?.blocked" size="small" type="info" effect="dark" style="font-size: 10px; padding: 0 4px; height: 20px; line-height: 20px">闭锁</el-tag>
                    </template>
                    <span v-else style="font-size: 12px; color: #999">正常</span>
                  </div>
                </template>
                <div style="display: flex; flex-direction: column; gap: 8px">
                  <div style="font-weight: 600; font-size: 13px; margin-bottom: 4px">品质描述 (QDS) — {{ row.name }}</div>
                  <div v-for="flag in qdsFlags" :key="flag.key" style="display: flex; align-items: center; justify-content: space-between">
                    <span style="font-size: 13px">{{ flag.label }}</span>
                    <el-switch
                      :model-value="!!(row.qds as any)?.[flag.key]"
                      size="small"
                      @change="(val: boolean) => toggleQDS(row, flag.key, val)"
                    />
                  </div>
                  <el-button size="small" type="primary" @click="clearQDS(row)" style="margin-top: 4px">清除全部</el-button>
                </div>
              </el-popover>
            </template>
          </el-table-column>
<el-table-column label="测点值更新时间" width="165">
             <template #default="{ row }">
               <span style="font-size: 12px; color: #666">
                 {{ formatTime(row.updated_at) }}
               </span>
             </template>
           </el-table-column>
           <!-- 置数 column: hide for client mode (data flows from slave → client, not controllable) -->
           <el-table-column label="置数" width="150" v-if="!isClientMode">
             <template #default="{ row }">
               <template v-if="row.point_type === 'AO' || row.point_type === 'DO'">
                 <span style="color: #c0c4cc; font-size: 12px">—</span>
               </template>
               <template v-else-if="row.point_type === 'DI'">
                 <el-switch
                    :model-value="!!setValues[row.ioa]"
                    :key="row.ioa"
                    @change="(val: boolean) => doSetValue(row, val ? 1 : 0)"
                    size="small"
                    active-text="ON"
                    inactive-text="OFF"
                  />
               </template>
               <template v-else>
                 <div style="display: flex; gap: 4px">
 <el-input-number
                      :model-value="setValues[row.ioa] ?? null"
                      size="small"
                      :step="row.point_type === 'PI' ? 1 : 0.1"
                      :controls="false"
                      style="width: 80px"
                      @update:model-value="(v: number | null) => { setValues[row.ioa] = (v ?? '') as string | number }"
                      @keydown.enter.prevent="() => doSetValue(row)"
                    />
                   <el-button size="small" type="primary" @click="doSetValue(row, undefined)">置数</el-button>
                 </div>
               </template>
             </template>
           </el-table-column>
            <!-- 自动变化 column: hide for client mode -->
            <el-table-column label="自动变化" width="120" v-if="!isClientMode">
              <template #default="{ row }">
                <template v-if="row.point_type === 'AO' || row.point_type === 'DO'">
                  <span style="color: #c0c4cc; font-size: 12px">—</span>
                </template>
                <template v-else-if="row.point_type === 'DI'">
                  <span style="color: #c0c4cc; font-size: 12px">—</span>
                </template>
                <template v-else>
                  <el-button size="small" :type="autoStrategies[row.ioa] ? 'success' : 'default'" @click="openAutoModal(row)">
                    {{ autoStrategyLabel(row.ioa) }}
                  </el-button>
                </template>
              </template>
            </el-table-column>
           <el-table-column label="操作" width="100" fixed="right">
              <template #default="{ row }">
                <el-tooltip content="查看趋势" placement="top">
                  <el-button size="small" text circle @click="quickTrend(row)" style="color: #3b82f6">
                    <el-icon><DataLine /></el-icon>
                  </el-button>
                </el-tooltip>
                <el-dropdown trigger="click" @command="(cmd: string) => handleRowAction(cmd, row)">
                  <el-button size="small" text circle>
                    <el-icon><MoreFilled /></el-icon>
                  </el-button>
                 <template #dropdown>
                    <el-dropdown-menu>
                      <el-dropdown-item command="copyIoa">
                        <el-icon><CopyDocument /></el-icon> 复制 IOA
                      </el-dropdown-item>
                      <el-dropdown-item command="copyName">
                        <el-icon><CopyDocument /></el-icon> 复制名称
                      </el-dropdown-item>
                      <el-dropdown-item divided command="viewTrend">
                        <el-icon><DataLine /></el-icon> 查看趋势
                      </el-dropdown-item>
                      <el-dropdown-item divided command="clearQDS" :disabled="!hasQDSFlags(row)">
                        ╳ 清除 QDS
                      </el-dropdown-item>
                    </el-dropdown-menu>
                 </template>
               </el-dropdown>
             </template>
           </el-table-column>
        </el-table>

         <div v-if="!isClientMode" style="font-size: 12px; color: #999; display: flex; gap: 16px; flex-wrap: wrap; margin-top: 12px; padding: 8px 0">
           <span><el-tag type="primary" size="small" effect="plain">AI</el-tag> 遥测 — 置数/自动变化均可用</span>
           <span><el-tag type="success" size="small" effect="plain">DI</el-tag> 遥信 — ON/OFF 开关置数</span>
           <span><el-tag type="warning" size="small" effect="plain">PI</el-tag> 遥脉 — 自动变化可用</span>
           <span><el-tag type="danger" size="small" effect="plain">AO/DO</el-tag> 置数和自动变化均不可用</span>
         </div>
         <div v-else style="font-size: 12px; color: #10b981; display: flex; gap: 16px; flex-wrap: wrap; margin-top: 12px; padding: 8px 0">
           <span>ℹ 客户端模式：数据由远端从站主动上送，不支持置数/自动变化操作。可通过 CommandPanel 发送总召唤和遥控。</span>
         </div>
      </el-card>
    </template>

    <template v-else>
      <el-card shadow="never">
        <el-empty description="实例未运行，请先在监控页面启动实例" />
      </el-card>
    </template>

    <!-- Auto-Change Config Dialog -->
    <el-dialog v-model="autoDialogVisible" title="自动变化配置" width="780px" :close-on-click-modal="false">
      <div style="margin-bottom: 12px; font-weight: 600; font-size: 14px; display: flex; align-items: center; gap: 8px; justify-content: space-between">
        <span>{{ autoDialogPointName }} (IOA: {{ autoDialogIOA }})</span>
        <span style="font-size: 12px; font-weight: 400; color: var(--text-muted, #64748b)">
          选择策略类型后配置参数，点击"确认启用"生效
        </span>
      </div>

      <!-- Visual Strategy Card Grid -->
      <div class="strategy-cards">
        <div
          v-for="strat in strategyCards" :key="strat.key"
          class="strategy-card"
          :class="{ active: autoStrategyTab === strat.key }"
          @click="autoStrategyTab = strat.key"
        >
          <div class="strategy-card-icon">{{ strat.icon }}</div>
          <div class="strategy-card-name">{{ strat.label }}</div>
          <div class="strategy-card-desc">{{ strat.desc }}</div>
        </div>
      </div>

      <!-- Quick templates -->
      <div style="margin-bottom: 10px; margin-top: 8px">
        <div style="font-size: 12px; color: var(--text-muted, #64748b); margin-bottom: 6px">快速模板</div>
        <div style="display: flex; flex-wrap: wrap; gap: 6px">
          <el-tag
            v-for="tpl in strategyTemplates" :key="tpl.key"
            :type="autoStrategyTab === tpl.key ? 'primary' : 'info'"
            effect="plain"
            style="cursor: pointer; padding: 2px 8px"
            @click="applyStrategyTemplate(tpl)"
          >
            {{ tpl.label }}
          </el-tag>
        </div>
      </div>

      <el-divider style="margin: 8px 0" />

        <div v-show="autoStrategyTab === 'increment'">
          <el-form label-width="100px" size="small">
            <el-form-item label="起始值">
              <el-input-number v-model="autoForm.start_value" :min="0" :step="1" style="width: 200px" />
            </el-form-item>
            <el-form-item label="步长">
              <el-input-number v-model="autoForm.step" :min="0.1" :step="0.1" style="width: 200px" />
            </el-form-item>
            <el-form-item label="变化周期(ms)">
              <el-input-number v-model="autoForm.period_ms" :min="100" :step="100" style="width: 200px" />
            </el-form-item>
            <el-form-item label="最大值">
              <el-input-number v-model="autoForm.max_value" :min="0" :step="1" style="width: 200px" />
            </el-form-item>
          </el-form>
          <div style="font-size: 12px; color: #999; margin-top: 8px">每个周期：最新值 = 上次值 + 步长，达最大值后从起始值重新开始</div>
        </div>
        <div v-show="autoStrategyTab === 'random'">
          <el-form label-width="100px" size="small">
            <el-form-item label="变化周期(ms)">
              <el-input-number v-model="autoForm.period_ms" :min="100" :step="100" style="width: 200px" />
            </el-form-item>
            <el-form-item label="最小值">
              <el-input-number v-model="autoForm.min_value" :min="0" :step="1" style="width: 200px" />
            </el-form-item>
            <el-form-item label="最大值">
              <el-input-number v-model="autoForm.max_value_r" :min="0" :step="1" style="width: 200px" />
            </el-form-item>
            <el-form-item label="小数位数">
              <el-radio-group v-model="autoForm.decimal_places">
                <el-radio :value="0">整数</el-radio>
                <el-radio :value="1">1位小数</el-radio>
              </el-radio-group>
            </el-form-item>
          </el-form>
        </div>
        <div v-show="autoStrategyTab === 'csv'">
          <el-form label-width="100px" size="small">
            <el-form-item label="CSV文件">
              <div style="display: flex; gap: 8px">
                <el-select v-model="autoForm.csv_file" placeholder="选择已有 CSV 文件" filterable clearable style="width: 200px" @visible-change="loadCSVFileList">
                  <el-option-group v-if="csvInstanceFiles.length > 0" label="实例文件">
                    <el-option v-for="f in csvInstanceFiles" :key="f.name" :label="f.name" :value="f.name">
                      <span>{{ f.name }}</span>
                      <span style="color: #909399; font-size: 11px; float: right">{{ formatFileSize(f.size) }}</span>
                    </el-option>
                  </el-option-group>
                  <el-option-group v-if="csvSharedFiles.length > 0" label="共享文件">
                    <el-option v-for="f in csvSharedFiles" :key="f.name" :label="f.name" :value="f.name">
                      <span>{{ f.name }}</span>
                      <span style="color: #909399; font-size: 11px; float: right">{{ formatFileSize(f.size) }}</span>
                    </el-option>
                  </el-option-group>
                </el-select>
                <el-button size="small" @click="triggerCSVUpload">上传</el-button>
                <input ref="csvUploadRef" type="file" accept=".csv" style="display: none" @change="uploadCSVFile" />
              </div>
            </el-form-item>
            <el-form-item label="时间格式">
              <el-radio-group v-model="autoForm.time_format">
                <el-radio value="relative">相对时间</el-radio>
                <el-radio value="absolute">绝对时刻 (hh:mm:ss)</el-radio>
              </el-radio-group>
            </el-form-item>
            <el-form-item label="时间单位" v-if="autoForm.time_format === 'relative'">
              <el-radio-group v-model="autoForm.time_unit">
                <el-radio value="ms">毫秒</el-radio>
                <el-radio value="s">秒</el-radio>
              </el-radio-group>
            </el-form-item>
            <el-form-item label="循环播放">
              <el-switch v-model="autoForm.csv_loop" active-text="循环" inactive-text="播一次" style="--el-switch-on-color: #10b981" />
              <span style="font-size: 12px; color: #909399; margin-left: 8px">{{ autoForm.csv_loop ? '播完后从头继续' : '播完后保持最后一个值' }}</span>
            </el-form-item>
          </el-form>
        </div>
        <div v-show="autoStrategyTab === 'max'">
          <el-form label-width="100px" size="small">
            <el-form-item label="ParaA(IOA列表)">
              <el-input v-model="autoForm.para_a" placeholder="多个IOA用分号隔开，如 16385;16386" />
            </el-form-item>
            <el-form-item label="ParaB(关联IOA)">
              <el-input v-model="autoForm.para_b" placeholder="关联IOA号（可选），为0时结果置0" />
            </el-form-item>
          </el-form>
          <div style="font-size: 12px; color: #999; margin-top: 8px">取 ParaA 中各 IOA 的最大值</div>
        </div>
        <div v-show="autoStrategyTab === 'min'">
          <el-form label-width="100px" size="small">
            <el-form-item label="ParaA(IOA列表)">
              <el-input v-model="autoForm.para_a" placeholder="多个IOA用分号隔开，如 16385;16386" />
            </el-form-item>
            <el-form-item label="ParaB(关联IOA)">
              <el-input v-model="autoForm.para_b" placeholder="关联IOA号（可选），为0时结果置0" />
            </el-form-item>
          </el-form>
          <div style="font-size: 12px; color: #999; margin-top: 8px">取 ParaA 中各 IOA 的最小值</div>
        </div>
        <div v-show="autoStrategyTab === 'soc'">
          <el-form label-width="120px" size="small">
            <el-form-item label="初始SOC(%)">
              <el-input-number v-model="autoForm.init_soc" :min="0" :max="100" :step="1" style="width: 200px" />
            </el-form-item>
            <el-form-item label="额定容量(kWh)">
              <el-input-number v-model="autoForm.rated_cap" :min="1" :step="1" style="width: 200px" />
            </el-form-item>
            <el-form-item label="功率AI点号">
              <el-input-number v-model="autoForm.power_ioa" :min="1" :step="1" style="width: 200px" />
            </el-form-item>
            <el-form-item label="积分周期(ms)">
              <el-input-number v-model="autoForm.integral_ms" :min="100" :step="100" style="width: 200px" />
            </el-form-item>
          </el-form>
        </div>
        <div v-show="autoStrategyTab === 'energy'">
          <el-form label-width="120px" size="small">
            <el-form-item label="初始电量(kWh)">
              <el-input-number v-model="autoForm.init_energy" :min="0" :step="1" style="width: 200px" />
            </el-form-item>
            <el-form-item label="统计类别">
              <el-radio-group v-model="autoForm.stat_type">
                <el-radio :value="0">充电量</el-radio>
                <el-radio :value="1">放电量</el-radio>
              </el-radio-group>
            </el-form-item>
            <el-form-item label="功率AI点号">
              <el-input-number v-model="autoForm.energy_power_ioa" :min="1" :step="1" style="width: 200px" />
            </el-form-item>
            <el-form-item label="积分周期(ms)">
              <el-input-number v-model="autoForm.energy_period_ms" :min="100" :step="100" style="width: 200px" />
            </el-form-item>
          </el-form>
        </div>
        <div v-show="autoStrategyTab === 'aofollow'">
          <el-form label-width="100px" size="small">
            <el-form-item label="关联AO点">
              <el-select v-model="autoForm.follow_ao_ioa" filterable placeholder="选择关联的AO点" style="width: 280px">
                <el-option
                  v-for="pt in aoPoints"
                  :key="pt.ioa"
                  :label="pt.name + ' (IOA: ' + pt.ioa + ')'"
                  :value="pt.ioa"
                />
              </el-select>
            </el-form-item>
          </el-form>
          <div style="font-size: 12px; color: #999; margin-top: 8px">本 AI/DI/PI 点将跟随指定 AO 点的控制值变化。当 AO 点通过 IEC104 协议被遥控时，自动同步更新。</div>
        </div>
        <div v-show="autoStrategyTab === 'apiupdate'">
          <el-form label-width="100px" size="small">
            <el-form-item label="初始值">
              <el-input-number v-model="autoForm.api_init_value" :min="0" :step="1" style="width: 200px" />
            </el-form-item>
          </el-form>
          <div style="font-size: 12px; color: #999; margin-top: 8px">此模式仅能通过 HTTP API 更新值，其他方式拒绝写入</div>
        </div>
        <div v-show="autoStrategyTab === 'manual'">
           <div style="padding: 20px; color: #999; font-size: 13px">
             此模式下引擎不自动计算值<br/>
             需通过 HTTP API 手动置数（PUT /api/v1/instances/{id}/points/{ioa}）<br/>
             适用于外部系统联调场景
           </div>
        </div>
        <div v-show="autoStrategyTab === 'timestamp'">
          <el-form label-width="120px" size="small">
            <el-form-item label="高位测点">
              <el-select v-model="autoForm.timestamp_high_ioa" filterable placeholder="选择高位 IOA" style="width: 280px">
                <el-option v-for="pt in timestampPointOptions" :key="pt.ioa" :label="pt.name + ' (IOA: ' + pt.ioa + ')'" :value="pt.ioa" :disabled="pt.ioa === autoForm.timestamp_low_ioa" />
              </el-select>
            </el-form-item>
            <el-form-item label="低位测点">
              <el-select v-model="autoForm.timestamp_low_ioa" filterable placeholder="选择低位 IOA" style="width: 280px">
                <el-option v-for="pt in timestampPointOptions" :key="pt.ioa" :label="pt.name + ' (IOA: ' + pt.ioa + ')'" :value="pt.ioa" :disabled="pt.ioa === autoForm.timestamp_high_ioa" />
              </el-select>
            </el-form-item>
            <el-form-item label="目标时间">
              <el-radio-group v-model="autoForm.timestamp_mode">
                <el-radio value="current">当前时间</el-radio>
                <el-radio value="next_quarter">下个整 15 分钟</el-radio>
                <el-radio value="next_hour">下个整点</el-radio>
              </el-radio-group>
            </el-form-item>
            <el-form-item label="时间戳格式">
              <el-radio-group v-model="autoForm.timestamp_format">
                <el-radio value="seconds">秒</el-radio>
                <el-radio value="milliseconds">毫秒</el-radio>
              </el-radio-group>
            </el-form-item>
            <el-form-item label="更新周期(ms)">
              <el-input-number v-model="autoForm.period_ms" :min="100" :step="100" style="width: 200px" />
            </el-form-item>
          </el-form>
          <el-alert title="策略将时间戳拆分为高位和低位，并分别写入所选 IOA；两个测点不能相同。" type="info" :closable="false" show-icon />
        </div>
        <div v-show="autoStrategyTab === 'custom'">
            <el-form label-width="100px" size="small">
              <el-form-item label="关联测点">
                <!-- 来源选择 => 当前实例 / 远程实例 -->
                <div style="display: flex; gap: 8px; margin-bottom: 8px; width: 100%">
                  <el-select v-model="pointSource" filterable
                    placeholder="选择测点来源" style="width: 220px"
                    @change="onPointSourceChange">
                    <el-option label="当前实例" :value="''" />
                    <el-option v-for="inst in remoteInstances" :key="inst.id"
                      :label="inst.name + ' (' + inst.id.slice(0,8) + ')'"
                      :value="inst.id" />
                  </el-select>
                  <el-select
                    v-model="customPointSearch"
                    filterable remote reserve-keyword
                    placeholder="搜索测点名称或 IOA"
                    :remote-method="searchPointsBySource"
                    :loading="sourceLoading"
                    style="width: 320px"
                    @change="addPointKey"
                  >
                    <el-option
                      v-for="pt in customPointOptions"
                      :key="pointSource ? pointSource + ':' + pt.ioa : String(pt.ioa)"
                      :label="pt.name + ' (IOA: ' + pt.ioa + ')'"
                      :value="pointSource ? pointSource + ':' + pt.ioa : String(pt.ioa)"
                    />
                  </el-select>
                  <el-button size="small" @click="clearCustomIoas">清空</el-button>
                </div>
                <!-- 已选测点标签 -->
                <div style="display: flex; flex-wrap: wrap; gap: 6px; min-height: 32px">
                  <el-tag
                    v-for="key in customSelectedIoas"
                    :key="key"
                    closable
                    :type="isCrossKey(key) ? 'warning' : ''"
                    @close="removeCustomIoa(key)"
                  >
                    {{ customIoaLabel(key) }}
                  </el-tag>
                </div>
                <div style="font-size: 12px; color: #999; margin-top: 4px">
                  已选 {{ customSelectedIoas.length }} 个测点（最少2个，最多50个）
                  <span v-if="customSelectedIoas.some(isCrossKey)" style="margin-left: 8px; color: #e6a23c">⚠ 橙色标签为跨实例测点</span>
                </div>
              </el-form-item>
             <el-form-item label="公式编辑">
               <div style="border: 1px solid #dcdfe6; border-radius: 4px; padding: 8px; min-height: 80px">
                 <div style="margin-bottom: 8px; min-height: 28px">
                   <el-tag v-for="(token, idx) in customFormulaTokens" :key="idx" size="small" style="margin-right: 4px">
                     {{ token }}
                   </el-tag>
                 </div>
                 <div style="display: flex; flex-wrap: wrap; gap: 4px">
                   <el-button v-for="op in formulaOperators" :key="op" size="small" @click="appendFormulaToken(op)">
                     {{ op }}
                   </el-button>
                   <el-button size="small" @click="appendFormulaToken('(')">(</el-button>
                   <el-button size="small" @click="appendFormulaToken(')')">)</el-button>
                   <el-button size="small" type="danger" plain @click="removeFormulaToken">退格</el-button>
                   <el-button size="small" type="warning" plain @click="clearFormulaTokens">清空</el-button>
                 </div>
                  <div style="margin-top: 8px; display: flex; flex-wrap: wrap; gap: 4px">
                    <el-button
                      v-for="(pt, idx) in customSelectedPoints"
                      :key="pt._crossInstanceId ? pt._crossInstanceId + ':' + pt.ioa : pt.ioa"
                      size="small"
                      @click="appendFormulaToken('{' + idx + '}')"
                    >
                      {{ pt.name }}({{ pt.ioa }})
                    </el-button>
                  </div>
               </div>
               <div style="font-size: 12px; color: #999; margin-top: 4px">
                 点击参数按钮插入如 {0}、{1} 等占位符，再点击运算符和括号构造公式
               </div>
             </el-form-item>
             <el-form-item label="计算周期(ms)">
               <el-input-number v-model="customForm.period_ms" :min="100" :step="100" style="width: 200px" />
             </el-form-item>
             <el-form-item label="公式预览">
               <el-input :model-value="customFormulaPreview" disabled type="textarea" :rows="2" />
             </el-form-item>
            </el-form>
          </div>
        <div v-show="autoStrategyTab === 'enos_replay'">
          <el-alert v-if="enosLegacy" type="warning" :closable="false" show-icon style="margin-bottom: 12px">
            <template #title>此策略使用旧版资产ID/测点ID参数，请重新选择 EnOS 项目和测点后保存。</template>
          </el-alert>
          <el-form label-width="100px" size="small">
            <el-form-item label="EnOS项目">
              <el-select v-model="autoForm.enos_project_id" placeholder="选择项目" style="width: 320px" @change="autoForm.enos_point_ref = ''">
                <el-option v-for="p in enosProjects" :key="p.id" :label="p.name" :value="p.id" />
              </el-select>
              <el-link type="primary" style="margin-left: 12px" @click="router.push('/enos')">管理项目</el-link>
            </el-form-item>
            <el-form-item label="测点">
              <el-select v-model="autoForm.enos_point_ref" placeholder="选择测点" filterable :disabled="!autoForm.enos_project_id" style="width: 320px">
                <el-option
                  v-for="pt in enosPointsOfProject"
                  :key="pt.id"
                  :label="`${pt.name}（${pt.point_id}${pt.unit ? ' · ' + pt.unit : ''}）`"
                  :value="pt.id"
                />
              </el-select>
            </el-form-item>
            <el-form-item label="模式">
              <el-radio-group v-model="autoForm.enos_mode">
                <el-radio-button label="realtime">实时跟随</el-radio-button>
                <el-radio-button label="history">历史回放</el-radio-button>
              </el-radio-group>
            </el-form-item>
            <template v-if="autoForm.enos_mode === 'history'">
              <el-form-item label="回放区间">
                <el-date-picker
                  v-model="enosRange"
                  type="datetimerange"
                  value-format="YYYY-MM-DD HH:mm:ss"
                  range-separator="至"
                  start-placeholder="开始"
                  end-placeholder="结束"
                  style="width: 380px"
                />
                <span style="margin-left: 8px; font-size: 12px; color: #909399">东八区</span>
              </el-form-item>
              <el-form-item label="回放倍速">
                <el-input-number v-model="autoForm.enos_replay_speed" :min="0.1" :max="10" :step="0.5" :precision="1" style="width: 200px" />
                <span style="margin-left: 8px; font-size: 12px; color: #909399">1.0 为原始速度，仅历史回放生效</span>
              </el-form-item>
              <el-form-item label="预读缓冲(分)">
                <el-input-number v-model="autoForm.enos_buffer_minutes" :min="1" :max="1440" :step="5" style="width: 200px" />
              </el-form-item>
            </template>
            <el-form-item label="初始值">
              <el-input-number v-model="autoForm.enos_init_value" :step="1" style="width: 200px" />
              <span style="margin-left: 8px; font-size: 12px; color: #909399">取到 EnOS 数据前写入一次</span>
            </el-form-item>
            <el-form-item label="输出模式">
              <el-select v-model="autoForm.enos_output_mode" style="width: 200px" @change="onEnOSOutputModeChange">
                <el-option label="直接写入" value="direct" />
                <el-option label="与目标测点取小" value="min_with_target" />
                <el-option label="与目标测点取大" value="max_with_target" />
              </el-select>
              <span style="margin-left: 8px; font-size: 12px; color: #909399">
                {{ autoForm.enos_output_mode === 'direct' ? '直接写入回放值' : 
                   autoForm.enos_output_mode === 'min_with_target' ? '回放值与目标值取较小者' : 
                   '回放值与目标值取较大者' }}
              </span>
            </el-form-item>
            <el-form-item v-if="autoForm.enos_output_mode !== 'direct'" label="目标测点">
              <el-select v-model="autoForm.enos_target_ioa" placeholder="选择测点" filterable style="width: 200px">
                <el-option
                  v-for="pt in points"
                  :key="pt.ioa"
                  :label="`${pt.name} (${pt.ioa})`"
                  :value="pt.ioa"
                />
              </el-select>
              <span style="margin-left: 8px; font-size: 12px; color: #909399">
                {{ autoForm.enos_output_mode === 'min_with_target' ? '回放值与此测点值取较小者写入' : '回放值与此测点值取较大者写入' }}
              </span>
            </el-form-item>
          </el-form>
          <el-alert type="info" :closable="false" show-icon>
            <template #title>
              <span>实时跟随：测点跟随 EnOS 当前值，延迟约 2 分钟。历史回放：按所选区间的原始节奏（或倍速）重放。</span>
            </template>
          </el-alert>
          <div style="margin-top: 12px; padding: 12px; background: var(--el-fill-color-light); border-radius: 4px;">
            <div style="font-size: 13px; color: var(--el-text-color-secondary); line-height: 1.6;">
              <p style="margin: 0 0 8px 0"><strong>配置说明：</strong></p>
              <ul style="margin: 0; padding-left: 20px;">
                <li>项目和测点在「EnOS 项目」页面维护，这里只需选择</li>
                <li>数据通道随策略自动启动，策略停止一段时间后自动关闭</li>
                <li>预读缓冲：历史回放提前加载的时长，只影响内存和拉取节奏</li>
              </ul>
            </div>
          </div>
        </div>
<template #footer>
         <div style="display: flex; justify-content: space-between; align-items: center">
           <span v-if="batchMode" style="font-size: 12px; color: #909399">已选 {{ Object.keys(selectedIoas).length }} 个测点，策略将应用到所有选中测点</span>
           <span v-else />
           <div style="display: flex; gap: 8px">
             <el-button @click="autoDialogVisible = false">取消</el-button>
             <el-button type="primary" @click="confirmAutoChange">确认启用</el-button>
           </div>
         </div>
       </template>
    </el-dialog>
    <PointTableEditor
      v-model:visible="pointEditorVisible"
      :instance-id="instanceId"
      :protocol="instanceProtocol"
      @saved="loadInstanceState"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted, onUnmounted, computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, DataLine, MoreFilled, CopyDocument, SuccessFilled, CircleCloseFilled } from '@element-plus/icons-vue'
import PointTableEditor from '../components/PointTableEditor.vue'
import CommandPanel from '../components/instance/CommandPanel.vue'
import ClientStatusCard from '../components/instance/ClientStatusCard.vue'
import { listEnOSProjects, type EnOSProject } from '../api/enos'
import {
  getPoints, setPointValue, setAutoChange, getAutoChange, batchAutoChange,
  exportAutoConfig as fetchExport, importAutoConfig as fetchImport,
  exportPointsCSV, uploadCSV, getInstance, listInstances, listCSVFiles, readCSVHeaders,
  deleteAutoChange, setPointQDS, getLatestPersistedSnapshot,
  type PointSnapshot, type InstanceState, type QualityDescriptor,
} from '../api'

const route = useRoute()
const router = useRouter()
const instanceId = computed(() => route.params.id as string)

const instanceName = ref('')
const instanceStatus = ref('')
const instanceProtocol = ref('iec104')
const instanceStats = ref<{ interrogations: number; controls: number; spontaneous: number; uptime_seconds: number } | null>(null)
const connectionStatus = ref<'connected' | 'disconnected'>('disconnected')
const clientRemoteAddr = ref('')
const clientRemotePort = ref(0)
const clientConfigData = ref<any>(null)
const isModbus = computed(() => instanceProtocol.value === 'modbus_tcp')
const isClientMode = computed(() => instanceProtocol.value === 'iec104_client')
const points = ref<PointSnapshot[]>([])
const refreshRate = ref(1000)
const pollingEnabled = ref(true)
const setValues = reactive<Record<number, string | number>>({})
const autoStrategies = reactive<Record<number, string>>({})
const selectedIoas = reactive<Record<number, boolean>>({})
const typeFilter = ref('')
const pointTypes = ['AI', 'DI', 'PI', 'AO', 'DO']
const filteredPoints = computed(() => {
  if (!typeFilter.value) return points.value
  return points.value.filter(p => p.point_type === typeFilter.value)
})
const importInputRef = ref<HTMLInputElement>()
const pointEditorVisible = ref(false)
const csvUploadRef = ref<HTMLInputElement>()

const csvMultiExpanded = ref(false)
const csvMultiRunning = ref(false)
const csvMultiUploadRef = ref<HTMLInputElement>()
const csvMultiFileLoaded = ref(false)
const csvMultiColCount = ref(0)
const csvMultiForm = reactive({
  csv_file: '',
  time_format: 'relative',
  time_unit: 'ms',
  csv_loop: true,
})
interface CSVMultiMapping {
  column: number
  ioa: number | null
}

const csvMultiMappings = reactive<CSVMultiMapping[]>([])
const csvMultiIoas = ref<number[]>([])
const csvMultiColNames = ref<string[]>([])
const csvUploading = ref(false) // original CSV column names

function isMappedCSVIOA(ioa: unknown): ioa is number {
  return typeof ioa === 'number' && Number.isInteger(ioa) && ioa >= 0
}

// Drag-drop state for CSV mapping reorder
const dragSrcIdx = ref(-1)
const dragOverIdx = ref(-1)
function onDragStart(idx: number, e: DragEvent) {
  dragSrcIdx.value = idx
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', String(idx))
  }
}
function onDragOver(idx: number) {
  dragOverIdx.value = idx
}
function onDragLeave() {
  dragOverIdx.value = -1
}
function onDrop(idx: number) {
  dragOverIdx.value = -1
  const src = dragSrcIdx.value
  if (src < 0 || src === idx) return
  const item = csvMultiMappings.splice(src, 1)[0]
  csvMultiMappings.splice(idx, 0, item)
  dragSrcIdx.value = -1
}
function removeCsvMapping(idx: number) {
  csvMultiMappings.splice(idx, 1)
}

let pollTimer: ReturnType<typeof setInterval> | null = null

// Auto-change dialog
const autoDialogVisible = ref(false)
const autoDialogIOA = ref(0)
const autoDialogPointName = ref('')
const autoStrategyTab = ref('increment')
const batchMode = ref(false)

const autoForm = reactive({
  start_value: 0,
  step: 1,
  period_ms: 1000,
  max_value: 100,
  min_value: 0,
  max_value_r: 100,
  decimal_places: 0,
  csv_file: '',
  time_format: 'absolute',
  time_unit: 'ms',
  csv_column_map: '',
  csv_loop: true,
  para_a: '',
  para_b: '',
  init_soc: 50,
  rated_cap: 100,
  power_ioa: 16385,
  integral_ms: 1000,
  init_energy: 0,
  stat_type: 0,
  energy_power_ioa: 16385,
  energy_period_ms: 1000,
  follow_ao_ioa: 20,
  api_init_value: 0,
  timestamp_high_ioa: 0,
  timestamp_low_ioa: 0,
  timestamp_mode: 'current',
  timestamp_format: 'seconds',
  // EnOS 策略参数
  enos_project_id: '',
  enos_point_ref: '',
  enos_mode: 'realtime',
  enos_start_time: '',
  enos_end_time: '',
  enos_replay_speed: 1.0,
  enos_buffer_minutes: 30,
  enos_init_value: 0,
  enos_output_mode: 'direct',
  enos_target_ioa: 0,
  enos_asset_id: '',
  enos_point_id: '',
})

// EnOS 项目列表，打开 EnOS 策略标签页时加载
const enosProjects = ref<EnOSProject[]>([])
const enosPointsOfProject = computed(() => {
  const p = enosProjects.value.find(x => x.id === autoForm.enos_project_id)
  return p ? p.points : []
})
// 旧版参数（只有资产 ID 和测点 ID，没有项目引用）
const enosLegacy = computed(() => !autoForm.enos_project_id && !!autoForm.enos_asset_id)
// 回放区间用一个日期范围控件，映射到开始和结束两个字段
const enosRange = computed<string[]>({
  get: () => (autoForm.enos_start_time && autoForm.enos_end_time ? [autoForm.enos_start_time, autoForm.enos_end_time] : []),
  set: (v: string[] | null) => {
    autoForm.enos_start_time = v?.[0] || ''
    autoForm.enos_end_time = v?.[1] || ''
  },
})

// EnOS 输出模式变更处理
const onEnOSOutputModeChange = () => {
  // 切换到直接模式时清空目标测点
  if (autoForm.enos_output_mode === 'direct') {
    autoForm.enos_target_ioa = 0
  }
}
async function loadEnOSProjects() {
  try {
    enosProjects.value = await listEnOSProjects()
  } catch (e: any) {
    ElMessage.error('加载 EnOS 项目失败: ' + (e?.response?.data?.error || e.message))
  }
}

watch(autoStrategyTab, (tab) => {
  if (tab === 'enos_replay') loadEnOSProjects()
})

// ---- CSV 文件列表 ----
const csvFileList = ref<{ name: string; size: number; modtime: string; shared: boolean }[]>([])
const csvInstanceFiles = computed(() => csvFileList.value.filter(f => !f.shared))
const csvSharedFiles = computed(() => csvFileList.value.filter(f => f.shared))
let csvFilesLoaded = false
async function loadCSVFileList(visible?: boolean) {
  if (visible === false) return
  if (csvFilesLoaded) return
  try {
    csvFileList.value = await listCSVFiles(instanceId.value)
    csvFilesLoaded = true
  } catch { /* ignore */ }
}
function formatFileSize(bytes: number): string {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / 1024 / 1024).toFixed(1) + ' MB'
}

// ---- 自定义公式相关状态 ----
const customSelectedIoas = ref<string[]>([])
const customPointSearch = ref('')
const customPointLoading = ref(false)
const customPointOptions = ref<PointSnapshot[]>([])
const customFormulaTokens = ref<string[]>([])
const formulaOperators = ['+', '-', '*', '/']

// ---- 跨实例选择状态 ----
const pointSource = ref('') // '' = local, other = instance ID
const sourceLoading = ref(false)
const remoteInstances = ref<{ id: string; name: string }[]>([])
// Cache remote points per instance ID to avoid repeated fetches
const remotePointsCache = ref<Record<string, PointSnapshot[]>>({})

const customForm = reactive({
  period_ms: 1000,
})

const customFormulaPreview = computed(() => {
  return customFormulaTokens.value.join(' ')
})

const aoPoints = computed(() => points.value.filter(p => p.point_type === 'AO'))
const timestampPointOptions = computed(() =>
  points.value.filter(p => p.point_type !== 'AO' && p.point_type !== 'DO'),
)

// 解析跨实例 key: "inst-abc:30001" → { instanceId, ioa }
function parseCrossKey(key: string): { instanceId: string; ioa: number } | null {
  const idx = key.indexOf(':')
  if (idx > 0) {
    const ioa = parseInt(key.slice(idx + 1))
    return isNaN(ioa) ? null : { instanceId: key.slice(0, idx), ioa }
  }
  return null
}

// 判断是否为跨实例引用
function isCrossKey(key: string): boolean {
  return key.indexOf(':') > 0
}

const customSelectedPoints = computed(() => {
  return customSelectedIoas.value
    .map(key => {
      const cross = parseCrossKey(key)
      if (cross) {
        const pts = remotePointsCache.value[cross.instanceId] || []
        const pt = pts.find(p => p.ioa === cross.ioa)
        return pt ? { ...pt, _crossInstanceId: cross.instanceId } : null
      }
      const ioa = parseInt(key)
      return points.value.find(p => p.ioa === ioa) || null
    })
    .filter(Boolean) as any[]
})

function customTagType(key: string): string {
  if (isCrossKey(key)) return 'warning'
  const ioa = parseInt(key)
  const pt = points.value.find(p => p.ioa === ioa)
  if (!pt) return ''
  switch (pt.point_type) {
    case 'AI': return ''
    case 'DI': return 'success'
    case 'PI': return 'warning'
    default: return 'info'
  }
}

function customIoaLabel(key: string): string {
  const cross = parseCrossKey(key)
  if (cross) {
    const inst = remoteInstances.value.find(i => i.id === cross.instanceId)
    const pts = remotePointsCache.value[cross.instanceId] || []
    const pt = pts.find(p => p.ioa === cross.ioa)
    const instName = inst?.name || cross.instanceId.slice(0, 8)
    const ptName = pt ? pt.name : 'IOA:' + cross.ioa
    return `${instName}→${ptName}`
  }
  const ioa = parseInt(key)
  const pt = points.value.find(p => p.ioa === ioa)
  return pt ? `${pt.name} (${ioa})` : `IOA:${ioa}`
}

function getCustomIoaIndex(key: string): number {
  return customSelectedIoas.value.indexOf(key)
}

function queryCustomPoints(query: string) {
  if (!query) {
    customPointOptions.value = []
    return
  }
  customPointLoading.value = true
  setTimeout(() => {
    const q = query.toLowerCase()
    customPointOptions.value = points.value.filter(p =>
      p.name.toLowerCase().includes(q) || String(p.ioa).includes(q)
    )
    customPointLoading.value = false
  }, 200)
}

function addCustomIoa(ioa: number) {
  addPointKey(String(ioa))
}

function addCrossPoint(key: string) {
  addPointKey(key)
}

function addPointKey(key: string) {
  if (customSelectedIoas.value.length >= 50) {
    ElMessage.warning('最多只能关联 50 个测点')
    return
  }
  if (!customSelectedIoas.value.includes(key)) {
    customSelectedIoas.value.push(key)
  }
  customPointSearch.value = ''
  customPointOptions.value = []
}

function removeCustomIoa(key: string) {
  const idx = customSelectedIoas.value.indexOf(key)
  if (idx >= 0) {
    customSelectedIoas.value.splice(idx, 1)
  }
}

function clearCustomIoas() {
  customSelectedIoas.value = []
  customFormulaTokens.value = []
}

// ---- 跨实例方法 ----
// ---- 跨实例: 加载实例列表 ----
async function loadRemoteInstances() {
  try {
    const all = await listInstances()
    remoteInstances.value = all
      .filter(inst => inst.id !== instanceId.value)
      .map(inst => ({ id: inst.id, name: inst.name }))
  } catch {}
}

// ---- 切换点源时延迟加载远程测点 ----
function onPointSourceChange(src: string) {
  if (!src) {
    // 切回本地，无需加载
    customPointOptions.value = []
    customPointSearch.value = ''
    return
  }
  if (!remotePointsCache.value[src]) {
    loadPointsForSource(src)
  }
}

async function loadPointsForSource(instId: string) {
  sourceLoading.value = true
  try {
    const res = await getPoints(instId)
    remotePointsCache.value[instId] = res.points.filter(
      p => p.point_type !== 'AO' && p.point_type !== 'DO'
    )
  } catch {
    ElMessage.error('获取远程实例测点失败')
    remotePointsCache.value[instId] = []
  } finally {
    sourceLoading.value = false
  }
}

// ---- 统一搜索: 根据 pointSource 决定搜索本地还是远程 ----
function searchPointsBySource(query: string) {
  sourceLoading.value = true
  setTimeout(() => {
    const src = pointSource.value
    if (!src) {
      // 搜索本地
      const q = query.toLowerCase()
      customPointOptions.value = points.value.filter(p =>
        !q || p.name.toLowerCase().includes(q) || String(p.ioa).includes(q)
      )
    } else {
      // 搜索远程
      const pts = remotePointsCache.value[src] || []
      const q = query.toLowerCase()
      customPointOptions.value = pts.filter(p =>
        !q || p.name.toLowerCase().includes(q) || String(p.ioa).includes(q)
      ) as any
    }
    sourceLoading.value = false
  }, 200)
}

function appendFormulaToken(token: string) {
  customFormulaTokens.value.push(token)
}

function removeFormulaToken() {
  customFormulaTokens.value.pop()
}

function clearFormulaTokens() {
  customFormulaTokens.value = []
}

function tagType(pt: string): string {
  switch (pt) {
    case 'AI': return 'primary'
    case 'DI': return 'success'
    case 'PI': return 'warning'
    case 'DO': return 'danger'
    case 'AO': return 'danger'
    default: return 'info'
  }
}

function pointTagType(pt: string): 'primary' | 'success' | 'warning' | 'danger' | 'info' {
  switch (pt) {
    case 'AI': return 'primary'
    case 'DI': return 'success'
    case 'PI': return 'warning'
    case 'DO': return 'danger'
    case 'AO': return 'danger'
    default: return 'info'
  }
}

function typeLabel(pt: string): string {
  switch (pt) {
    case 'AI': return 'AI 遥测'
    case 'DI': return 'DI 遥信'
    case 'PI': return 'PI 遥脉'
    case 'DO': return 'DO 遥控'
    case 'AO': return 'AO 遥调'
    default: return pt
  }
}

// ── QDS helpers ──
const qdsFlags = [
  { key: 'invalid', label: '无效', color: 'danger' },
  { key: 'not_topical', label: '非当前', color: 'warning' },
  { key: 'substituted', label: '替代', color: 'warning' },
  { key: 'overflow', label: '溢出', color: 'danger' },
  { key: 'blocked', label: '闭锁', color: 'info' },
] as const

function hasQDSFlags(row: PointSnapshot): boolean {
  if (!row.qds) return false
  return row.qds.invalid || row.qds.not_topical || row.qds.substituted || row.qds.overflow || row.qds.blocked
}

async function toggleQDS(row: PointSnapshot, key: string, val: boolean) {
  if (!row.qds) return
  const updated: QualityDescriptor = { ...row.qds, [key]: val }
  try {
    const result = await setPointQDS(route.params.id as string, row.ioa, updated)
    if (result.qds) {
      row.qds = result.qds
    }
    ElMessage.success(`QDS ${key} 已${val ? '设置' : '清除'}`)
  } catch (e: any) {
    ElMessage.error('QDS 更新失败: ' + (e?.response?.data?.error || e.message))
  }
}

async function clearQDS(row: PointSnapshot) {
  const empty: QualityDescriptor = { invalid: false, not_topical: false, substituted: false, overflow: false, blocked: false }
  try {
    const result = await setPointQDS(route.params.id as string, row.ioa, empty)
    if (result.qds) {
      row.qds = result.qds
    }
    ElMessage.success('QDS 已清除')
  } catch (e: any) {
    ElMessage.error('QDS 清除失败: ' + (e?.response?.data?.error || e.message))
  }
}

function addSelectedToTrend() {
  const selected = points.value.filter(p => selectedIoas[p.ioa])
  if (selected.length === 0) {
    ElMessage.warning('请先勾选测点')
    return
  }
  const traces = selected.map(p => ({
    instId: instanceId.value,
    inst: instanceName.value,
    ioa: p.ioa,
    name: p.name,
    unit: '',
    alias: '',
    colorIdx: 0,
    pointType: p.point_type,
  }))
  try {
    localStorage.setItem('trend_pending_traces', JSON.stringify(traces))
  } catch { /* ignore */ }
  router.push('/trend')
}

function quickTrend(row: PointSnapshot) {
  const trace = [{
    instId: instanceId.value,
    inst: instanceName.value,
    ioa: row.ioa,
    name: row.name,
    unit: '',
    alias: '',
    colorIdx: 0,
    pointType: row.point_type,
  }]
  try {
    localStorage.setItem('trend_pending_traces', JSON.stringify(trace))
  } catch { /* ignore */ }
  router.push('/trend')
}

function handleRowAction(cmd: string, row: PointSnapshot) {
  if (cmd === 'copyIoa') {
    navigator.clipboard.writeText(String(row.ioa)).then(() => {
      ElMessage.success(`已复制 IOA: ${row.ioa}`)
    }).catch(() => {
      ElMessage.warning('复制失败，请手动复制')
    })
  } else if (cmd === 'copyName') {
    navigator.clipboard.writeText(row.name).then(() => {
      ElMessage.success(`已复制名称: ${row.name}`)
    }).catch(() => {
      ElMessage.warning('复制失败，请手动复制')
    })
  } else if (cmd === 'viewTrend') {
    router.push(`/trend?instance=${instanceId.value}&ioa=${row.ioa}&name=${encodeURIComponent(row.name)}`)
  } else if (cmd === 'clearQDS') {
    clearQDS(row)
  }
}

function formatTime(ts: string): string {
  if (!ts) return ''
  return ts.replace('T', ' ').substring(0, 23)
}

function fmtDuration(s: number): string {
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  return h > 0 ? `${h}h${m}m` : `${m}m`
}

function onCommandSent(ioa: number) {
  // Refresh points after sending command to show updated value
  fetchPoints()
}

function displayValue(p: PointSnapshot): string {
  if (p.point_type === 'DI') return p.bool_value ? 'ON' : 'OFF'
  if (p.point_type === 'DO') return p.bool_value ? '1' : '0'
  if (p.point_type === 'AI') return p.value.toFixed(2)
  if (p.point_type === 'PI') return String(p.int_value)
  if (p.point_type === 'AO') return String(p.value)
  return String(p.value)
}

function autoStrategyLabel(ioa: number): string {
  return autoStrategies[ioa] || '配置'
}

// DI 用 setValues[ioa] 存储用户最近一次点击的值，
// 初始化时设为后端当前值，此后只随用户点击更新，不再被后端轮询覆盖

function goBack() {
  router.push('/monitor')
}

function onSelectionChange(rows: PointSnapshot[]) {
  Object.keys(selectedIoas).forEach(k => delete selectedIoas[+k])
  rows.forEach(r => selectedIoas[r.ioa] = true)
}


// Use the last durable sample for the first visible state. Live polling then
// immediately takes over, so this remains compatible with old/disabled servers.
async function loadPersistedSnapshot() {
  if (!instanceId.value || points.value.length === 0) return
  try {
    const snapshot = await getLatestPersistedSnapshot(instanceId.value)
    const byIOA = new Map(snapshot.points.map(p => [p.ioa, p]))
    for (const point of points.value) {
      const saved = byIOA.get(point.ioa)
      if (!saved) continue
      point.value = saved.value
      point.bool_value = saved.bool_value
      point.int_value = saved.int_value
      point.updated_at = new Date(saved.timestamp).toISOString()
    }
  } catch {
    // The persistence API intentionally remains optional for rolling upgrades.
  }
}
async function fetchPoints() {
   if (!instanceId.value) return  // 防御性检查：instanceId 为空时直接返回
   try {
     const res = await getPoints(instanceId.value)
     const newPts = res.points || []
     // 首次加载或点集数量变化时整体替换；否则按 IOA 原地更新，避免整表重渲染
     if (points.value.length !== newPts.length) {
       points.value = newPts
     } else {
       const byIOA = new Map(newPts.map(p => [p.ioa, p]))
       for (const p of points.value) {
         const np = byIOA.get(p.ioa)
         if (np) {
           p.value = np.value
           p.bool_value = np.bool_value
           p.int_value = np.int_value
           p.updated_at = np.updated_at
           p.qds = np.qds
         }
       }
     }
     // 仅初始化 AI/PI/DI 的置数输入框初值，AO/DO 无置数 UI 不初始化
     newPts.forEach(p => {
       if (p.ioa in setValues) return
       if (p.point_type === 'AI' || p.point_type === 'PI') {
         setValues[p.ioa] = p.value
       } else if (p.point_type === 'DI') {
         setValues[p.ioa] = p.bool_value ? 1 : 0
       }
     })
   } catch (e: any) {
     // silent on polling errors
   }
 }

function restartPolling() {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
  if (instanceStatus.value !== 'running' || !pollingEnabled.value) return
  pollTimer = setInterval(fetchPoints, refreshRate.value)
}

function togglePolling(val: boolean) {
  if (val) {
    restartPolling()



  } else {
    if (pollTimer) {
      clearInterval(pollTimer)
      pollTimer = null
    }
  }
}

async function doSetValue(row: PointSnapshot, overrideVal?: number | undefined) {
  const ioa = row.ioa
  let val: number | undefined = overrideVal

  if (val === undefined) {
    const raw = setValues[ioa]
    if (raw !== undefined && raw !== '') {
      val = parseFloat(String(raw))
      if (isNaN(val)) val = undefined
    }
    if (val === undefined) {
      ElMessage.warning('请先输入要置数的值')
      return
    }
  }

  let body: any
  if (row.point_type === 'DI') {
    body = { bool_value: val !== 0 }
  } else if (row.point_type === 'PI') {
    body = { int_value: Math.round(val) }
  } else {
    body = { value: val }
  }

  try {
    await setPointValue(instanceId.value, ioa, body)
    setValues[ioa] = val
    ElMessage.success(`${row.name} 已置数为 ${val}`)
  } catch (e: any) {
    ElMessage.error('置数失败: ' + (e?.response?.data?.error || e.message))
  }
}

// Strategy card definitions (visual strategy configurator)
const strategyCards = [
  { key: 'increment', icon: '📈', label: '递增', desc: '步进变化，达最大值回起始值' },
  { key: 'random', icon: '🎲', label: '随机', desc: '在范围内随机波动' },
  { key: 'csv', icon: '📼', label: 'CSV回放', desc: '按CSV时序文件回放' },
  { key: 'max', icon: '📊', label: 'MAX', desc: '取多测点最大值' },
  { key: 'min', icon: '📉', label: 'MIN', desc: '取多测点最小值' },
  { key: 'soc', icon: '🔋', label: 'SOC计算', desc: '储能荷电状态积分' },
  { key: 'energy', icon: '⚡', label: '电量计算', desc: '累计充电/放电量' },
  { key: 'aofollow', icon: '🔗', label: 'AO关联', desc: '跟随遥控值联动' },
  { key: 'apiupdate', icon: '🌐', label: '接口更新', desc: '仅允许API写入' },
  { key: 'manual', icon: '✋', label: '手动置数', desc: '引擎不自动计算' },
  { key: 'custom', icon: '🧮', label: '自定义公式', desc: '四则运算表达式' },
  { key: 'timestamp', icon: '🕒', label: '时间戳', desc: '拆分写入高位和低位测点' },
  { key: 'enos_replay', icon: '📡', label: 'EnOS回放', desc: 'EnOS实时跟随或历史回放' },
]

// Strategy template presets
const strategyTemplates = [
  { key: 'increment', label: '📈 递增爬坡', params: { start_value: 0, step: 1, period_ms: 1000, max_value: 100 } },
  { key: 'increment', label: '🐢 负荷爬坡(慢)', params: { start_value: 0, step: 1, period_ms: 5000, max_value: 100 } },
  { key: 'random', label: '🎲 随机波动', params: { min_value: 0, max_value_r: 100, period_ms: 1000, decimal_places: 1 } },
  { key: 'random', label: '⚡ 频率波动', params: { min_value: 498, max_value_r: 502, period_ms: 200, decimal_places: 1 } },
  { key: 'random', label: '🚨 越限告警', params: { min_value: 180, max_value_r: 260, period_ms: 1000, decimal_places: 1 } },
  { key: 'soc', label: '🔋 SOC充放循环', params: { init_soc: 50, rated_cap: 100, integral_ms: 1000 } },
  { key: 'energy', label: '⚡ 电量累计', params: { init_energy: 0, stat_type: 0, energy_power_ioa: 16385, energy_period_ms: 1000 } },
  { key: 'aofollow', label: '🔗 AO跟随联动', params: { follow_ao_ioa: 0 } },
  { key: 'manual', label: '✋ 手动置数', params: {} },
  { key: 'timestamp', label: '🕒 当前时间戳', params: { timestamp_mode: 'current', timestamp_format: 'seconds', period_ms: 1000 } },
  { key: 'csv', label: '📋 CSV回放', params: { csv_loop: true, time_format: 'relative', time_unit: 'ms' } },
]

function applyStrategyTemplate(tpl: typeof strategyTemplates[0]) {
  autoStrategyTab.value = tpl.key
  // Reset params to template defaults
  const defaults = {
    start_value: 0, step: 1, period_ms: 1000, max_value: 100,
    min_value: 0, max_value_r: 100, decimal_places: 0,
    csv_file: '', time_format: 'absolute', time_unit: 'ms', csv_loop: true,
    para_a: '', para_b: '',
    init_soc: 50, rated_cap: 100, power_ioa: 16385, integral_ms: 1000,
    init_energy: 0, stat_type: 0, energy_power_ioa: 16385, energy_period_ms: 1000,
    follow_ao_ioa: 20, api_init_value: 0,
    timestamp_high_ioa: 0, timestamp_low_ioa: 0,
    timestamp_mode: 'current', timestamp_format: 'seconds',
  }
  Object.assign(autoForm, defaults, tpl.params)
}

async function openAutoModal(row: PointSnapshot) {
  autoDialogIOA.value = row.ioa
  autoDialogPointName.value = row.name
  batchMode.value = false
  autoDialogVisible.value = true

  resetAutoForm()
  loadRemoteInstances()
  loadCSVFileList()

  try {
    const cfg = await (await import('../api')).getAutoChange(instanceId.value, row.ioa)
    if (cfg) {
      autoStrategyTab.value = cfg.strategy
      Object.assign(autoForm, cfg.params)
      if (cfg.strategy === 'custom') {
        if (cfg.params.custom_ioas) {
          customSelectedIoas.value = cfg.params.custom_ioas.split(';')
        }
        if (cfg.params.custom_formula) {
          customFormulaTokens.value = cfg.params.custom_formula.split(' ').filter(t => t !== '')
        }
        if (cfg.params.period_ms) {
          customForm.period_ms = cfg.params.period_ms
        }
      }
    }
  } catch {
    autoStrategyTab.value = 'increment'
  }
}

function openBatchModal() {
  if (Object.keys(selectedIoas).length === 0) {
    ElMessage.warning('请先勾选测点')
    return
  }
  autoDialogIOA.value = 0
  autoDialogPointName.value = '批量配置'
  batchMode.value = true
  resetAutoForm()
  autoStrategyTab.value = 'increment'
  autoDialogVisible.value = true
}

function resetAutoForm() {
    Object.assign(autoForm, {
      start_value: 0, step: 1, period_ms: 1000, max_value: 100,
      min_value: 0, max_value_r: 100, decimal_places: 0,
      csv_file: '', time_format: 'absolute', time_unit: 'ms', csv_column_map: '',
      para_a: '', para_b: '',
      init_soc: 50, rated_cap: 100, power_ioa: 16385, integral_ms: 1000,
      init_energy: 0, stat_type: 0, energy_power_ioa: 16385, energy_period_ms: 1000,
      follow_ao_ioa: 0, api_init_value: 0,
      enos_project_id: '', enos_point_ref: '', enos_mode: 'realtime', enos_start_time: '', enos_end_time: '',
      enos_replay_speed: 1, enos_buffer_minutes: 30, enos_init_value: 0, 
      enos_output_mode: 'direct', enos_target_ioa: 0,
      enos_asset_id: '', enos_point_id: '',
      timestamp_high_ioa: 0, timestamp_low_ioa: 0,
      timestamp_mode: 'current', timestamp_format: 'seconds',
    })
    customSelectedIoas.value = []
    customFormulaTokens.value = []
    customForm.period_ms = 1000
  }

async function confirmAutoChange() {
  const params: any = {}
  const strategy = autoStrategyTab.value

  switch (strategy) {
    case 'increment':
      params.start_value = autoForm.start_value
      params.step = autoForm.step
      params.period_ms = autoForm.period_ms
      params.max_value = autoForm.max_value
      break
    case 'random':
      params.period_ms = autoForm.period_ms
      params.min_value = autoForm.min_value
      params.max_value_r = autoForm.max_value_r
      params.decimal_places = autoForm.decimal_places
      break
    case 'csv':
      params.csv_file = autoForm.csv_file
      params.time_format = autoForm.time_format
      params.time_unit = autoForm.time_unit
      params.csv_loop = autoForm.csv_loop
      break
    case 'max':
    case 'min':
      params.para_a = autoForm.para_a
      params.para_b = autoForm.para_b
      break
    case 'soc':
      params.init_soc = autoForm.init_soc
      params.rated_cap = autoForm.rated_cap
      params.power_ioa = autoForm.power_ioa
      params.integral_ms = autoForm.integral_ms
      break
    case 'energy':
      params.init_energy = autoForm.init_energy
      params.stat_type = autoForm.stat_type
      params.energy_power_ioa = autoForm.energy_power_ioa
      params.energy_period_ms = autoForm.energy_period_ms
      break
case 'aofollow':
       params.follow_ao_ioa = autoForm.follow_ao_ioa
       break
     case 'apiupdate':
       params.api_init_value = autoForm.api_init_value
       break
     case 'manual':
       break
     case 'timestamp':
       if (!autoForm.timestamp_high_ioa || !autoForm.timestamp_low_ioa) {
         ElMessage.error('请选择时间戳高位和低位测点')
         return
       }
       if (autoForm.timestamp_high_ioa === autoForm.timestamp_low_ioa) {
         ElMessage.error('时间戳高位和低位测点不能相同')
         return
       }
       params.timestamp_high_ioa = autoForm.timestamp_high_ioa
       params.timestamp_low_ioa = autoForm.timestamp_low_ioa
       params.timestamp_mode = autoForm.timestamp_mode
       params.timestamp_format = autoForm.timestamp_format
       params.period_ms = autoForm.period_ms
       break
     case 'custom':
       params.custom_ioas = customSelectedIoas.value.join(';')
       params.custom_formula = customFormulaPreview.value
       params.period_ms = customForm.period_ms
       break
     case 'enos_replay':
       if (!autoForm.enos_project_id) {
         ElMessage.error('请选择 EnOS 项目')
         return
       }
       if (!autoForm.enos_point_ref) {
         ElMessage.error('请选择 EnOS 测点')
         return
       }
       params.enos_project_id = autoForm.enos_project_id
       params.enos_point_ref = autoForm.enos_point_ref
       params.enos_mode = autoForm.enos_mode
       params.enos_init_value = autoForm.enos_init_value
       params.enos_output_mode = autoForm.enos_output_mode
       if (autoForm.enos_output_mode !== 'direct' && autoForm.enos_target_ioa) {
         params.enos_target_ioa = autoForm.enos_target_ioa
       }
       if (autoForm.enos_mode === 'history') {
         if (!autoForm.enos_start_time || !autoForm.enos_end_time) {
           ElMessage.error('请选择历史回放区间')
           return
         }
         params.enos_start_time = autoForm.enos_start_time
         params.enos_end_time = autoForm.enos_end_time
         params.enos_replay_speed = autoForm.enos_replay_speed
         params.enos_buffer_minutes = autoForm.enos_buffer_minutes
       }
       break
   }

  if (params.period_ms && params.period_ms < 100) {
    ElMessage.error('变化周期不能小于 100ms')
    return
  }

  const config = { strategy, enabled: true, params }

  try {
    if (batchMode.value && Object.keys(selectedIoas).length > 0) {
      const ioas = Object.keys(selectedIoas).map(Number)
      await batchAutoChange(instanceId.value, { ioas, config })
      ElMessage.success(`已批量配置 ${ioas.length} 个测点`)
      ioas.forEach(ioa => autoStrategies[ioa] = strategyLabel(strategy))
    } else if (autoDialogIOA.value) {
      await setAutoChange(instanceId.value, autoDialogIOA.value, config)
      ElMessage.success('自动变化配置已保存')
      autoStrategies[autoDialogIOA.value] = strategyLabel(strategy)
    }
    autoDialogVisible.value = false
  } catch (e: any) {
    ElMessage.error('配置失败: ' + (e?.response?.data?.error || e.message))
  }
}

function strategyLabel(s: string): string {
  const map: Record<string, string> = {
    increment: '递增', random: '随机', csv: 'CSV', max: 'MAX',
    min: 'MIN', soc: 'SOC', energy: '电量', aofollow: 'AO关联', apiupdate: '接口更新', manual: '手动', timestamp: '时间戳',
    enos_replay: 'EnOS回放',
  }
  return map[s] || s
}

async function exportAutoConfig() {
  try {
    const blob = await fetchExport(instanceId.value)
    downloadBlob(blob, `auto_changes_${instanceId.value}.csv`)
    ElMessage.success('自动变化配置已导出')
  } catch (e: any) {
    ElMessage.error('导出失败: ' + (e?.response?.data?.error || e.message))
  }
}

function triggerImport() {
  importInputRef.value?.click()
}

async function importAutoConfig(e: Event) {
  const input = e.target as HTMLInputElement
  if (!input.files?.length) return
  try {
    await fetchImport(instanceId.value, input.files[0])
    ElMessage.success(`已导入自动变化配置`)
    input.value = ''
  } catch (e: any) {
    ElMessage.error('导入失败: ' + (e?.response?.data?.error || e.message))
  }
}

async function exportCSVData() {
  try {
    const blob = await exportPointsCSV(instanceId.value)
    downloadBlob(blob, `points_${instanceId.value}.csv`)
    ElMessage.success('CSV 数据已导出')
  } catch (e: any) {
    ElMessage.error('导出失败: ' + (e?.response?.data?.error || e.message))
  }
}

function triggerCSVUpload() {
  csvUploadRef.value?.click()
}

async function uploadCSVFile(e: Event) {
  const input = e.target as HTMLInputElement
  if (!input.files?.length) return
  try {
    const res = await uploadCSV(instanceId.value, input.files[0])
    autoForm.csv_file = res.filename
    ElMessage.success('CSV 上传成功')
    input.value = ''
    csvFilesLoaded = false
    loadCSVFileList()
  } catch (e: any) {
    ElMessage.error('CSV 上传失败: ' + (e?.response?.data?.error || e.message))
  }
}

function triggerCsvMultiUpload() {
  csvMultiUploadRef.value?.click()
}

async function uploadCsvMultiFile(e: Event) {
  const input = e.target as HTMLInputElement
  if (!input.files?.length) return
  const file = input.files[0]
  try {
    const res = await uploadCSV(instanceId.value, file)
    ElMessage.success('CSV 上传成功')
    input.value = ''
    csvFilesLoaded = false
    loadCSVFileList()

    // Parse content from local file object
    const text = await file.text()
    parseCSVContent(text)
    csvMultiForm.csv_file = res.filename
    csvMultiFileLoaded.value = true
  } catch (e: any) {
    ElMessage.error('CSV 上传失败: ' + (e?.response?.data?.error || e.message))
  }
}

function parseCSVContent(text: string) {
  const lines = text.trim().split('\n')
  if (lines.length >= 1) {
    const headers = lines[0].split(',').map(h => h.trim())
    const valueCols = headers.slice(1)
    csvMultiColCount.value = Math.min(valueCols.length, 10)
    csvMultiColNames.value = valueCols

    const aiPoints = points.value
      .filter(p => p.point_type === 'AI')
      .sort((a, b) => a.ioa - b.ioa)

    csvMultiMappings.length = 0
    for (let i = 0; i < csvMultiColCount.value; i++) {
      let matchedIoa: number | null = null
      const colName = valueCols[i] || ''
      if (colName) {
        const exact = points.value.find(p =>
          p.name.toLowerCase().trim() === colName.toLowerCase().trim()
        )
        if (exact) matchedIoa = exact.ioa
      }
      if (matchedIoa === null && i < aiPoints.length) {
        matchedIoa = aiPoints[i].ioa
      }
      csvMultiMappings.push({ column: i + 1, ioa: matchedIoa })
    }
  }
}

// 从服务器加载 CSV 文件内容并解析列映射
async function loadCSVMappings() {
  if (!csvMultiForm.csv_file) return
  csvUploading.value = true
  csvMultiFileLoaded.value = false
  try {
    const content = await readCSVHeaders(instanceId.value, csvMultiForm.csv_file)
    parseCSVContent(content)
    csvMultiFileLoaded.value = true
    ElMessage.success(`已解析 ${csvMultiColCount.value} 列`)
  } catch {
    csvMultiMappings.length = 0
    csvMultiColCount.value = 0
    csvMultiColNames.value = []
    ElMessage.warning('无法读取 CSV 文件内容')
  } finally {
    csvUploading.value = false
  }
}

function addCsvMultiMapping() {
  if (csvMultiMappings.length >= csvMultiColCount.value || csvMultiMappings.length >= 10) return
  const usedColumns = new Set(csvMultiMappings.map(mapping => mapping.column))
  const column = Array.from({ length: csvMultiColCount.value }, (_, index) => index + 1)
    .find(candidate => !usedColumns.has(candidate))
  if (column === undefined) return
  csvMultiMappings.push({ column, ioa: null })
}

async function saveCsvMultiConfig() {
  const activeMappings = csvMultiMappings.filter((mapping): mapping is CSVMultiMapping & { ioa: number } =>
    isMappedCSVIOA(mapping.ioa),
  )
  if (activeMappings.length === 0) {
    ElMessage.warning('请至少映射一个测点')
    return
  }
  if (!csvMultiForm.csv_file) {
    ElMessage.warning('请先上传 CSV 文件')
    return
  }

  const promises = activeMappings.map(mapping =>
    setAutoChange(instanceId.value, mapping.ioa, {
      strategy: 'csv',
      enabled: true,
      params: {
        csv_file: csvMultiForm.csv_file,
        time_format: csvMultiForm.time_format,
        time_unit: csvMultiForm.time_unit,
        csv_column_map: JSON.stringify({ [mapping.column]: mapping.ioa }),
        csv_loop: csvMultiForm.csv_loop,
      },
    })
  )

  try {
    await Promise.all(promises)
    csvMultiRunning.value = true
    csvMultiIoas.value = activeMappings.map(m => m.ioa)
    ElMessage.success(`已启用 ${activeMappings.length} 个测点的 CSV 回放`)
    await fetchPoints()
  } catch (e: any) {
    ElMessage.error('保存失败: ' + (e?.response?.data?.error || e.message))
  }
}

async function stopCsvMultiConfig() {
  try {
    await ElMessageBox.confirm('确定停止 CSV 多测点回放？', '确认', { type: 'warning' })
  } catch {
    return
  }

  const stopPromises = csvMultiIoas.value.map(ioa =>
    setPointValue(instanceId.value, ioa, { value: points.value.find(p => p.ioa === ioa)?.value || 0 }).catch(() => {})
  )
  await Promise.all(stopPromises)

  const delPromises = csvMultiIoas.value.map(ioa =>
    deleteAutoChange(instanceId.value, ioa).catch(() => {})
  )
  await Promise.all(delPromises)

  csvMultiRunning.value = false
  csvMultiIoas.value = []
  ElMessage.success('CSV 多测点回放已停止')
  await fetchPoints()
}

function downloadBlob(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.click()
  URL.revokeObjectURL(url)
}

async function restoreCsvMultiState() {
  const csvPoints: { ioa: number; col: number; file: string; timeFormat: string; timeUnit: string; csvLoop: boolean }[] = []
  const results = await Promise.all(
    points.value.map(p => getAutoChange(instanceId.value, p.ioa).catch(() => null))
  )
  for (const cfg of results) {
    if (cfg && cfg.strategy === 'csv' && cfg.enabled && cfg.params.csv_column_map) {
      try {
        const map = JSON.parse(cfg.params.csv_column_map)
        const entries = Object.entries(map)
        if (entries.length === 1) {
          const col = parseInt(entries[0][0])
          csvPoints.push({ ioa: cfg.ioa, col, file: cfg.params.csv_file || '', timeFormat: cfg.params.time_format || 'relative', timeUnit: cfg.params.time_unit || 'ms', csvLoop: cfg.params.csv_loop !== false })
        }
      } catch {}
    }
  }
  if (csvPoints.length === 0) return

  csvPoints.sort((a, b) => a.col - b.col)
  csvMultiRunning.value = true
  csvMultiIoas.value = csvPoints.map(p => p.ioa)
  csvMultiForm.csv_file = csvPoints[0].file
  csvMultiForm.time_format = csvPoints[0].timeFormat
  csvMultiForm.time_unit = csvPoints[0].timeUnit
  csvMultiForm.csv_loop = csvPoints[0].csvLoop
  csvMultiFileLoaded.value = true

  const maxCol = Math.max(...csvPoints.map(p => p.col))
  csvMultiColCount.value = maxCol
  csvMultiMappings.length = 0
  for (let i = 1; i <= maxCol; i++) {
    const point = csvPoints.find(item => item.col === i)
    csvMultiMappings.push({ column: i, ioa: point ? point.ioa : null })
  }
}

async function loadInstanceState() {
  try {
    const state: InstanceState = await getInstance(instanceId.value)
    instanceName.value = state.name
    instanceStatus.value = state.status
    instanceProtocol.value = state.protocol || 'iec104'
    if (state.stats) {
      instanceStats.value = {
        interrogations: state.stats.interrogations || 0,
        controls: state.stats.controls || 0,
        spontaneous: state.stats.spontaneous || 0,
        uptime_seconds: state.stats.uptime_seconds || 0,
      }
      connectionStatus.value = state.stats.client_connected ? 'connected' : 'disconnected'
    } else {
      instanceStats.value = null
      connectionStatus.value = 'disconnected'
    }
    // Extract client config for remote address display
    if (state.iec104_client_config) {
      clientRemoteAddr.value = state.iec104_client_config.remote_addr || ''
      clientRemotePort.value = state.iec104_client_config.remote_port || 0
      clientConfigData.value = state.iec104_client_config
    }
  } catch {
    instanceName.value = instanceId.value
    instanceStatus.value = 'stopped'
    instanceProtocol.value = 'iec104'
    instanceStats.value = null
    connectionStatus.value = 'disconnected'
  }
}

async function initPage() {
  if (pollTimer) { clearInterval(pollTimer); pollTimer = null }
  await loadInstanceState()
  if (instanceStatus.value === 'running') {
    await fetchPoints()
    await loadPersistedSnapshot()
    await restoreCsvMultiState()
    pollingEnabled.value = true
    restartPolling()
  } else {
    pollingEnabled.value = false
  }
  loadCSVFileList()
}

watch(instanceId, () => { initPage() })

onMounted(initPage)

onUnmounted(() => {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
})
</script>

<style scoped>
.strategy-cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(120px, 1fr));
  gap: 8px;
  margin-bottom: 4px;
}
.strategy-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  padding: 10px 6px;
  border: 1px solid var(--el-border-color);
  border-radius: 8px;
  cursor: pointer;
  transition: all 0.2s;
  background: var(--el-fill-color-light);
}
.strategy-card:hover {
  border-color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
}
.strategy-card.active {
  border-color: var(--el-color-primary);
  background: var(--el-color-primary-light-8);
  box-shadow: 0 2px 8px rgba(59,130,246,0.15);
}
.strategy-card-icon {
  font-size: 24px;
  line-height: 1.2;
}
.strategy-card-name {
  font-size: 12px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}
.strategy-card-desc {
  font-size: 10px;
  color: var(--el-text-color-secondary);
  text-align: center;
  line-height: 1.3;
}

/* CSV mapping drag-reorder */
.csv-mapping-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 4px;
  border-bottom: 1px solid var(--el-border-color-light, #f0f0f0);
  border-radius: 6px;
  transition: background 0.15s, border-color 0.15s;
  cursor: default;
}
.csv-mapping-row.drag-over {
  background: rgba(59, 130, 246, 0.08);
  border: 1px dashed var(--el-color-primary);
  margin: -1px 0;
}
.csv-mapping-row:active {
  cursor: grabbing;
}
.drag-handle {
  flex-shrink: 0;
  font-size: 16px;
  color: #64748b;
  cursor: grab;
  padding: 0 2px;
  user-select: none;
  line-height: 1;
}
.drag-handle:active {
  cursor: grabbing;
}
.csv-col-badge {
  flex-shrink: 0;
  width: 100px;
  font-family: 'JetBrains Mono', monospace;
  font-size: 12px;
  font-weight: 600;
  color: #3b82f6;
  background: rgba(59,130,246,.1);
  padding: 4px 8px;
  border-radius: 4px;
  text-align: center;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
</style>
