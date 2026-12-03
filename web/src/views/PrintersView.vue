<script setup lang="ts">
// 打印机管理：列表 / 重新扫描 / 添加网络打印机 / 能力详情 / 测试页 / 启停 / 删除 / ACL
import { ref, reactive, computed, onMounted, onUnmounted } from 'vue'
import { get, post, patch, put, del } from '../api'
import { isAdmin } from '../auth'
import { toast } from '../toast'
import Modal from '../components/Modal.vue'
import Icon from '../components/Icon.vue'

const admin = isAdmin()
const printers = ref<any[]>([])
const loading = ref(false)
const rescanning = ref(false)

// 添加打印机对话框
const addOpen = ref(false)
const addForm = reactive({ name: '', driver: 'raw', host: '', port: 9100, uri: '', queue: '' })
const adding = ref(false)

// 能力详情对话框
const capOpen = ref(false)
const capPrinter = ref<any>(null)
const caps = ref<any>(null)
const capLoading = ref(false)

// ACL 对话框
const aclOpen = ref(false)
const aclPrinter = ref<any>(null)
const aclList = ref<any[]>([])
const aclNew = reactive({ client_id: '', can_print: true, can_raw: false })
const clients = ref<any[]>([])

const stateMap: Record<string, { cls: string; label: string }> = {
  idle: { cls: 'green', label: '空闲' },
  processing: { cls: 'blue', label: '处理中' },
  stopped: { cls: 'red', label: '已停止' },
  offline: { cls: 'gray', label: '离线' },
  paused: { cls: 'yellow', label: '已暂停' },
}

// 状态原因中文映射（IPP/Spooler 通用关键词）
const reasonMap: Record<string, string> = {
  'offline-report': '设备离线',
  'connecting-to-device': '正在连接设备',
  'media-empty': '缺纸',
  'media-jam': '卡纸',
  'media-low': '纸张不足',
  'toner-low': '墨粉不足',
  'toner-empty': '无墨粉',
  'door-open': '舱门打开',
  'output-bin-full': '出纸盒已满',
  'marker-supply-low': '耗材不足',
  'marker-supply-empty': '耗材耗尽',
  error: '设备错误',
  paused: '队列已暂停',
}

function reasonLabel(r: string) {
  const base = r.replace(/-(report|warning|error)$/, '')
  return reasonMap[base] || reasonMap[r] || r
}

function stateInfo(p: any) {
  const s = p.capabilities?.state || ''
  return stateMap[s] || { cls: 'gray', label: s || '未知' }
}
function stateReasons(p: any): string[] {
  return (p.capabilities?.state_reason || []).map(reasonLabel)
}
function rejecting(p: any) {
  // 仅在状态已知时展示「拒绝任务」，避免未知状态误报
  return !!p.capabilities?.state && p.capabilities?.accepting === false
}
function driverLabel(d: string) {
  const m: Record<string, string> = { winspool: 'Windows 系统', cups: 'CUPS 系统', raw: 'RAW 9100', ipp: 'IPP 网络', mock: '模拟' }
  return m[d] || d
}

async function load() {
  loading.value = true
  try {
    printers.value = (await get<any[]>('/api/v1/printers')) || []
  } catch {
    /* 已 toast */
  } finally {
    loading.value = false
  }
}

async function rescan() {
  rescanning.value = true
  try {
    const r = await post<{ added: number }>('/api/v1/printers/rescan')
    toast(`扫描完成，新增 ${r?.added ?? 0} 台打印机`, 'success')
    load()
  } catch {
    /* 已 toast */
  } finally {
    rescanning.value = false
  }
}

function openAdd() {
  Object.assign(addForm, { name: '', driver: 'raw', host: '', port: 9100, uri: '', queue: '' })
  addOpen.value = true
}

async function submitAdd() {
  if (!addForm.name.trim()) return toast('请输入打印机名称', 'warning')
  const body: any = { name: addForm.name.trim(), driver: addForm.driver }
  if (addForm.driver === 'raw') {
    if (!addForm.host.trim()) return toast('请输入主机地址', 'warning')
    body.config = { host: addForm.host.trim(), port: Number(addForm.port) || 9100 }
  } else if (addForm.driver === 'ipp') {
    // IPP：优先完整 URI，否则 host + queue 组合
    if (addForm.uri.trim()) {
      body.uri = addForm.uri.trim()
    } else if (addForm.host.trim()) {
      body.config = { host: addForm.host.trim(), queue: addForm.queue.trim() || undefined }
    } else {
      return toast('请输入 IPP URI 或主机地址', 'warning')
    }
  }
  adding.value = true
  try {
    await post('/api/v1/printers', body)
    toast('打印机已添加', 'success')
    addOpen.value = false
    load()
  } catch {
    /* 已 toast */
  } finally {
    adding.value = false
  }
}

async function toggle(p: any) {
  try {
    await patch(`/api/v1/printers/${p.id}`, { enabled: !p.enabled })
    toast(p.enabled ? '已禁用' : '已启用', 'success')
    load()
  } catch {
    /* 已 toast */
  }
}

async function remove(p: any) {
  if (!confirm(`确定删除打印机「${p.name}」吗？`)) return
  try {
    await del(`/api/v1/printers/${p.id}`)
    toast('已删除', 'success')
    load()
  } catch {
    /* 已 toast */
  }
}

async function testPage(p: any) {
  try {
    await post(`/api/v1/printers/${p.id}/test-page`)
    toast('测试页任务已提交', 'success')
  } catch {
    /* 已 toast */
  }
}

async function openCaps(p: any) {
  capPrinter.value = p
  caps.value = null
  capOpen.value = true
  capLoading.value = true
  try {
    caps.value = await get(`/api/v1/printers/${p.id}/capabilities`)
  } catch {
    /* 已 toast */
  } finally {
    capLoading.value = false
  }
}

async function openAcl(p: any) {
  aclPrinter.value = p
  aclOpen.value = true
  Object.assign(aclNew, { client_id: '', can_print: true, can_raw: false })
  try {
    const [a, c] = await Promise.all([
      get<any[]>(`/api/v1/printers/${p.id}/acl`),
      get<any[]>('/api/v1/clients'),
    ])
    aclList.value = a || []
    clients.value = c || []
  } catch {
    /* 已 toast */
  }
}

async function saveAcl(row: any) {
  try {
    await put(`/api/v1/printers/${aclPrinter.value.id}/acl/${row.client_id}`, {
      can_print: row.can_print,
      can_raw: row.can_raw,
    })
    toast('权限已保存', 'success')
  } catch {
    /* 已 toast */
  }
}

async function addAcl() {
  if (!aclNew.client_id.trim()) return toast('请选择或输入客户端 ID', 'warning')
  try {
    await put(`/api/v1/printers/${aclPrinter.value.id}/acl/${aclNew.client_id.trim()}`, {
      can_print: aclNew.can_print,
      can_raw: aclNew.can_raw,
    })
    toast('权限已添加', 'success')
    aclNew.client_id = ''
    aclList.value = (await get<any[]>(`/api/v1/printers/${aclPrinter.value.id}/acl`)) || []
  } catch {
    /* 已 toast */
  }
}

function clientName(id: string) {
  return clients.value.find((c) => c.id === id)?.name || ''
}

// 列表每 30 秒自动刷新（与后端状态周期同步保持一致）
let timer: ReturnType<typeof setInterval> | null = null
onMounted(() => {
  load()
  timer = setInterval(load, 30000)
})
onUnmounted(() => {
  if (timer) clearInterval(timer)
})
</script>

<template>
  <div class="page-head">
    <h1>打印机管理</h1>
    <div v-if="admin" class="btn-row">
      <button class="btn sm" :disabled="rescanning" @click="rescan">
        <Icon name="refresh" :size="15" /> {{ rescanning ? '扫描中…' : '重新扫描系统打印机' }}
      </button>
      <button class="btn sm primary" @click="openAdd"><Icon name="plus" :size="15" /> 添加网络打印机</button>
    </div>
  </div>

  <div class="card">
    <div v-if="printers.length" class="table-wrap">
      <table>
        <thead>
          <tr>
            <th>名称</th><th>驱动</th><th>类型</th><th>状态</th><th>启用</th><th>操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="p in printers" :key="p.id">
            <td class="wrap">{{ p.name }}</td>
            <td>{{ driverLabel(p.driver) }}</td>
            <td>{{ p.is_system ? '系统' : '网络' }}</td>
            <td>
              <span class="badge" :class="stateInfo(p).cls" :title="stateReasons(p).join('、')">{{ stateInfo(p).label }}</span>
              <span v-if="rejecting(p)" class="badge red" style="margin-left: 4px">拒绝任务</span>
              <div v-if="stateReasons(p).length" class="muted" style="font-size: 12px; margin-top: 2px">{{ stateReasons(p).join('、') }}</div>
            </td>
            <td>
              <label class="switch">
                <input type="checkbox" :checked="p.enabled" :disabled="!admin" @change="toggle(p)" />
                <span class="track" />
              </label>
            </td>
            <td>
              <div class="btn-row">
                <button class="btn sm" @click="openCaps(p)">能力详情</button>
                <button class="btn sm" @click="testPage(p)">测试页</button>
                <button v-if="admin" class="btn sm" @click="openAcl(p)">权限</button>
                <button v-if="admin && !p.is_system" class="btn sm danger" @click="remove(p)">删除</button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-else class="empty">{{ loading ? '加载中…' : '暂无打印机，请点击「重新扫描系统打印机」' }}</div>
  </div>

  <!-- 添加网络打印机 -->
  <Modal v-if="addOpen" title="添加网络打印机" @close="addOpen = false">
    <div class="field">
      <label>名称</label>
      <input v-model="addForm.name" type="text" placeholder="例如：办公室激光打印机" />
    </div>
    <div class="field">
      <label>驱动类型</label>
      <select v-model="addForm.driver">
        <option value="raw">RAW（TCP 9100 直连）</option>
        <option value="ipp">IPP（网络打印协议）</option>
        <option value="mock">模拟（测试用）</option>
      </select>
    </div>
    <template v-if="addForm.driver === 'raw'">
      <div class="form-row">
        <div class="field">
          <label>主机地址</label>
          <input v-model="addForm.host" type="text" placeholder="192.168.1.50" />
        </div>
        <div class="field">
          <label>端口</label>
          <input v-model.number="addForm.port" type="number" placeholder="9100" />
        </div>
      </div>
    </template>
    <template v-else-if="addForm.driver === 'ipp'">
      <div class="field">
        <label>IPP URI（优先）</label>
        <input v-model="addForm.uri" type="text" placeholder="ipp://192.168.1.50:631/ipp/print" />
        <div class="hint">填写完整 URI 后下方主机/队列可留空</div>
      </div>
      <div class="form-row">
        <div class="field">
          <label>主机地址</label>
          <input v-model="addForm.host" type="text" placeholder="192.168.1.50" />
        </div>
        <div class="field">
          <label>队列名</label>
          <input v-model="addForm.queue" type="text" placeholder="ipp/print" />
        </div>
      </div>
    </template>
    <p v-else class="muted">模拟驱动不连接真实设备，用于功能测试。</p>
    <div class="btn-row" style="justify-content: flex-end">
      <button class="btn" @click="addOpen = false">取消</button>
      <button class="btn primary" :disabled="adding" @click="submitAdd">{{ adding ? '添加中…' : '添加' }}</button>
    </div>
  </Modal>

  <!-- 能力详情 -->
  <Modal v-if="capOpen" :title="`能力详情：${capPrinter?.name || ''}`" @close="capOpen = false">
    <div v-if="capLoading" class="empty">正在查询打印机能力…</div>
    <template v-else-if="caps">
      <dl class="kv">
        <dt>型号</dt><dd>{{ caps.make_model || '未知' }}</dd>
        <dt>状态</dt>
        <dd>
          <span class="badge" :class="(stateMap[caps.state] || { cls: 'gray' }).cls">
            {{ (stateMap[caps.state] || { label: caps.state || '未知' }).label }}
          </span>
          <span v-if="caps.accepting === false" class="badge red" style="margin-left: 6px">拒绝任务</span>
        </dd>
        <dt>支持格式</dt>
        <dd><div class="tag-list"><span v-for="f in caps.formats || []" :key="f" class="tag">{{ f }}</span><span v-if="!(caps.formats || []).length" class="muted">未知</span></div></dd>
        <dt>纸张</dt>
        <dd><div class="tag-list"><span v-for="m in caps.media || []" :key="m" class="tag">{{ m }}</span><span v-if="!(caps.media || []).length" class="muted">未知</span></div></dd>
        <dt>单双面</dt>
        <dd><div class="tag-list"><span v-for="s in caps.sides || []" :key="s" class="tag">{{ s }}</span><span v-if="!(caps.sides || []).length" class="muted">未知</span></div></dd>
        <dt>彩色</dt><dd>{{ caps.color ? '支持' : '不支持 / 未知' }}</dd>
        <dt>分辨率</dt>
        <dd><div class="tag-list"><span v-for="r in caps.resolutions || []" :key="r" class="tag">{{ r }}</span><span v-if="!(caps.resolutions || []).length" class="muted">未知</span></div></dd>
        <dt>最大份数</dt><dd>{{ caps.copies_max || '未知' }}</dd>
        <dt v-if="(caps.state_reason || []).length">状态原因</dt>
        <dd v-if="(caps.state_reason || []).length">{{ caps.state_reason.map(reasonLabel).join('、') }}</dd>
      </dl>
    </template>
    <div v-else class="empty">能力查询失败</div>
  </Modal>

  <!-- ACL 权限管理 -->
  <Modal v-if="aclOpen" :title="`客户端权限：${aclPrinter?.name || ''}`" @close="aclOpen = false">
    <div v-if="aclList.length" class="table-wrap">
      <table>
        <thead>
          <tr><th>客户端</th><th>可打印</th><th>可 RAW</th><th>操作</th></tr>
        </thead>
        <tbody>
          <tr v-for="row in aclList" :key="row.client_id">
            <td class="wrap">
              {{ clientName(row.client_id) || '客户端' }}
              <div class="mono muted">{{ row.client_id }}</div>
            </td>
            <td><input type="checkbox" v-model="row.can_print" style="width: 16px; height: 16px" /></td>
            <td><input type="checkbox" v-model="row.can_raw" style="width: 16px; height: 16px" /></td>
            <td><button class="btn sm" @click="saveAcl(row)">保存</button></td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-else class="empty">暂无授权记录</div>
    <h3 style="margin-top: 14px">新增授权</h3>
    <div class="field">
      <label>客户端</label>
      <select v-if="clients.length" v-model="aclNew.client_id">
        <option value="">请选择客户端</option>
        <option v-for="c in clients" :key="c.id" :value="c.id">{{ c.name }}（{{ c.id }}）</option>
      </select>
      <input v-else v-model="aclNew.client_id" type="text" placeholder="客户端 ID" />
    </div>
    <label class="check"><input type="checkbox" v-model="aclNew.can_print" /> 允许打印</label>
    <label class="check"><input type="checkbox" v-model="aclNew.can_raw" /> 允许 RAW 直发（高风险，需独立授权）</label>
    <div class="btn-row" style="justify-content: flex-end">
      <button class="btn primary" @click="addAcl">添加授权</button>
    </div>
  </Modal>
</template>