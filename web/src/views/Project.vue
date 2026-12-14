<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { readApi, writeApi } from '../api'
import { canWrite, canEditProjectEnv, isSuper, refreshSession } from '../stores/opsAuth'
import { copyText } from '../utils/clipboard'

const route = useRoute()
const router = useRouter()
const project = ref(null)
const bindings = ref([])
const envs = ref([])
const sshCreds = ref([])
const gitCreds = ref([])
const err = ref('')
const busy = ref(false)
const jobLog = ref(null)
const bindForm = ref(emptyBindForm())
const showBind = ref(false)
const editingPeId = ref('')
/** 由「复制」打开的新建抽屉 */
const bindFromCopy = ref(false)
const showProjectEdit = ref(false)
const projectForm = ref({ name: '', description: '' })
const showHistory = ref(false)
const historyPe = ref(null)
const historyItems = ref([])
const historyTotal = ref(0)
const historyKept = ref(30)
const historyBusy = ref(false)
const historyExpanded = ref('')
const historyWidth = ref(560)
const historyDragging = ref(false)
const bindWidth = ref(600)
const bindDragging = ref(false)
/** @type {import('vue').Ref<string>} */
const copiedLogKey = ref('')
let copiedLogTimer = 0

const id = computed(() => String(route.params.id || ''))

function emptyBindForm() {
  return {
    name: '',
    envId: '',
    sshCredIds: [],
    gitCredId: '',
    gitUrl: '',
    gitRef: 'master',
    syncMode: 'none',
    remotePath: '',
    remoteOwner: '',
    script: '',
    workDir: ''
  }
}

/** 发布脚本随行数增高，最少 6 行、最多 30 行 */
const scriptRows = computed(() => {
  const n = String(bindForm.value.script || '').split('\n').length
  return Math.min(30, Math.max(6, n))
})

/** 发布目标：优先该环境 SSH 主机；兼容仍带主机的公共 SSH */
const bindEnvSshHosts = computed(() => {
  const envId = bindForm.value.envId
  if (!envId) return []
  return sshCreds.value
    .filter((c) => c.host && (c.envId === envId || !c.envId))
    .slice()
    .sort((a, b) => {
      if (!!a.envId !== !!b.envId) return a.envId ? -1 : 1
      return String(a.name || '').localeCompare(String(b.name || ''), 'zh')
    })
})

/** 公共 / 环境 Git 认证凭据（仓库地址在任务的 gitUrl 填写） */
const bindGitCreds = computed(() => {
  const envId = bindForm.value.envId
  const list = gitCreds.value
  if (!envId) return list
  return list.filter((c) => !c.envId || c.envId === envId)
})

const syncUpload = computed(() => bindForm.value.syncMode === 'upload')

function historyBtnClass(status) {
  if (status === 'ok') return 'btn-history-ok'
  if (status === 'warn') return 'btn-history-warn'
  if (status === 'failed') return 'btn-history-failed'
  return ''
}

function hasStatus(status) {
  return status === 'ok' || status === 'warn' || status === 'failed' || status === 'running' || status === 'pending'
}

function statusClass(status) {
  if (status === 'ok') return 'ok'
  if (status === 'warn') return 'warn'
  if (status === 'failed') return 'failed'
  if (status === 'running') return 'running'
  if (status === 'pending') return 'pending'
  return ''
}

function statusLabel(status) {
  if (status === 'ok') return '成功'
  if (status === 'warn') return '成功(有报错)'
  if (status === 'failed') return '失败'
  if (status === 'running') return '进行中'
  if (status === 'pending') return '排队'
  return status || '—'
}

async function load() {
  err.value = ''
  try {
    // 先同步会话快照，再拉任务，避免本地缺 projectEnvIds 时有权却无「编辑」
    if (canWrite.value) await refreshSession()
    const data = await readApi.project(id.value)
    project.value = data?.project || null
    bindings.value = Array.isArray(data?.envs) ? data.envs : []
    const e = await readApi.environments()
    envs.value = Array.isArray(e?.items) ? e.items : []
    const c = await readApi.credentials()
    const items = Array.isArray(c?.items) ? c.items : []
    sshCreds.value = items.filter((x) => x.type === 'ssh')
    gitCreds.value = items.filter((x) => x.type === 'git')
  } catch (e) {
    err.value = e?.message || '加载失败'
  }
}

function envName(envId) {
  return envs.value.find((e) => e.id === envId)?.name || envId
}

function taskTitle(pe) {
  return pe?.name || envName(pe?.envId) || '发布任务'
}

/** 同一基名最多 20 个副本：副本、副本01 … 副本19 */
const COPY_NAME_MAX = 20
const COPY_SUFFIX_RE = / 副本(\d{2})?$/

/** 去掉末尾「 副本」/「 副本NN」，得到复制基名 */
function copyTaskBaseName(name) {
  let s = String(name || '').trim()
  if (!s) return ''
  while (COPY_SUFFIX_RE.test(s)) {
    s = s.replace(COPY_SUFFIX_RE, '').trim()
  }
  return s
}

/**
 * 在项目已有任务名中取下一个可用副本名。
 * 顺序：基名 副本 → 基名 副本01 → … → 基名 副本19；占满则返回 ''。
 */
function nextCopyTaskName(base, existingNames) {
  const root = String(base || '').trim()
  if (!root) return ''
  const taken = new Set(
    (Array.isArray(existingNames) ? existingNames : []).map((n) => String(n || '').trim()).filter(Boolean)
  )
  const suffixes = ['副本']
  for (let i = 1; i < COPY_NAME_MAX; i++) {
    suffixes.push(`副本${String(i).padStart(2, '0')}`)
  }
  for (const suf of suffixes) {
    const candidate = `${root} ${suf}`
    if (!taken.has(candidate)) return candidate
  }
  return ''
}

function padDeployCount(n) {
  return String(Math.max(0, Number(n) || 0)).padStart(4, '0')
}

const jobLogPe = computed(() => {
  const peId = jobLog.value?.projectEnvId
  if (!peId) return null
  return bindings.value.find((p) => p.id === peId) || null
})

const jobLogHeading = computed(() => {
  const pe = jobLogPe.value
  const title = pe ? taskTitle(pe) : '发布任务'
  return `${title} · ${padDeployCount(pe?.deployCount)}`
})

function openEditProject() {
  if (!project.value) return
  projectForm.value = {
    name: project.value.name || '',
    description: project.value.description || ''
  }
  showProjectEdit.value = true
}

async function saveProject() {
  err.value = ''
  if (!String(projectForm.value.name || '').trim()) {
    err.value = '请填写项目名称'
    return
  }
  busy.value = true
  try {
    const p = await writeApi.updateProject(id.value, {
      name: projectForm.value.name,
      description: projectForm.value.description
    })
    project.value = { ...project.value, ...p }
    showProjectEdit.value = false
  } catch (e) {
    err.value = e?.message || '保存项目失败'
  } finally {
    busy.value = false
  }
}

async function removeProject() {
  if (!isSuper.value || !project.value) return
  const name = project.value.name || '该项目'
  if (!confirm(`删除项目「${name}」及其全部发布任务与历史？此操作不可恢复。`)) return
  busy.value = true
  err.value = ''
  try {
    await writeApi.deleteProject(id.value)
    showProjectEdit.value = false
    router.push('/')
  } catch (e) {
    err.value = e?.message || '删除项目失败'
  } finally {
    busy.value = false
  }
}

function peSshIds(pe) {
  if (Array.isArray(pe?.sshCredIds) && pe.sshCredIds.length) {
    return [...pe.sshCredIds]
  }
  if (pe?.sshCredId) return [pe.sshCredId]
  return []
}

function openBind(pe) {
  if (pe) {
    if (!canEditProjectEnv(pe.id)) return
    editingPeId.value = pe.id
    bindFromCopy.value = false
    bindForm.value = {
      name: pe.name || '',
      envId: pe.envId,
      sshCredIds: peSshIds(pe),
      gitCredId: pe.gitCredId || '',
      gitUrl: pe.gitUrl || '',
      gitRef: pe.gitRef || 'master',
      syncMode: pe.syncMode || 'none',
      remotePath: pe.remotePath || '',
      remoteOwner: pe.remoteOwner || '',
      script: pe.script || '',
      workDir: pe.workDir || ''
    }
  } else {
    if (!isSuper.value) return
    editingPeId.value = ''
    bindFromCopy.value = false
    bindForm.value = {
      ...emptyBindForm(),
      script: 'echo deploy && hostname'
    }
  }
  showBind.value = true
}

/** 复制为新建：仅超管；名称按 副本 / 副本01… 递增，同基名最多 20 个 */
function openCopyBind(pe) {
  if (!pe || !isSuper.value) return
  err.value = ''
  const raw = String(pe.name || '').trim() || taskTitle(pe)
  const base = copyTaskBaseName(raw) || raw
  const nextName = nextCopyTaskName(
    base,
    bindings.value.map((b) => b.name)
  )
  if (!nextName) {
    err.value = `「${base}」的副本已达上限（${COPY_NAME_MAX} 个：副本、副本01…副本19），请先改名或删除多余副本`
    return
  }
  editingPeId.value = ''
  bindFromCopy.value = true
  const envId = pe.envId
  const sshCredIds = peSshIds(pe).filter((cid) =>
    sshCreds.value.some((c) => c.id === cid && c.host && (c.envId === envId || !c.envId))
  )
  const gitCredId = pe.gitCredId || ''
  const gitOk = !gitCredId || gitCreds.value.some((c) => c.id === gitCredId && (!c.envId || c.envId === envId))
  bindForm.value = {
    name: nextName,
    envId,
    sshCredIds,
    gitCredId: gitOk ? gitCredId : '',
    gitUrl: pe.gitUrl || '',
    gitRef: pe.gitRef || 'master',
    syncMode: pe.syncMode || 'none',
    remotePath: pe.remotePath || '',
    remoteOwner: pe.remoteOwner || '',
    script: pe.script || '',
    workDir: pe.workDir || ''
  }
  showBind.value = true
}

function onBindEnvChange() {
  // 换环境：默认全选该环境 SSH 主机；清掉不属于新环境的 Git 认证
  bindForm.value.sshCredIds = bindEnvSshHosts.value.map((c) => c.id)
  if (!bindGitCreds.value.some((c) => c.id === bindForm.value.gitCredId)) {
    bindForm.value.gitCredId = ''
  }
}

function selectAllSshHosts() {
  bindForm.value.sshCredIds = bindEnvSshHosts.value.map((c) => c.id)
}

function clearSshHosts() {
  bindForm.value.sshCredIds = []
}

function sshHostLabel(c) {
  const port = c.port ? `:${c.port}` : ''
  const scope = c.envId ? '' : '[公共] '
  return `${scope}${c.name} · ${c.host}${port}`
}

/** 与后端 normalizeRemoteOwner 一致，仅用于展示 */
function formatRemoteOwner(raw) {
  const s = String(raw || '').trim()
  if (!s) return 'root:root'
  const i = s.search(/[:.]/)
  if (i >= 0) {
    const user = s.slice(0, i)
    const group = s.slice(i + 1)
    if (!user || !group) return 'root:root'
    return `${user}:${group}`
  }
  return `${s}:${s}`
}

function taskSummary(pe) {
  const lines = []
  const n = peSshIds(pe).length
  if (n > 0) lines.push(n === 1 ? '1 台主机' : `${n} 台主机`)
  if (pe.syncMode === 'upload') {
    lines.push(`${pe.gitUrl || '（未填仓库）'} @ ${pe.gitRef || 'master'}`)
    lines.push(`→ ${pe.remotePath || '（未填远端）'} (${formatRemoteOwner(pe.remoteOwner)})`)
  }
  if (pe.workDir) lines.push(`dir: ${pe.workDir}`)
  if (pe.script) lines.push(pe.script)
  else if (pe.syncMode === 'upload') lines.push('（仅同步，无脚本）')
  return lines.join('\n') || '（无脚本）'
}

async function saveBind() {
  err.value = ''
  if (editingPeId.value) {
    if (!canEditProjectEnv(editingPeId.value)) {
      err.value = '无权编辑该发布任务'
      return
    }
  } else if (!isSuper.value) {
    err.value = '项目管理不可添加发布任务'
    return
  }
  if (!String(bindForm.value.name || '').trim()) {
    err.value = '请填写任务名称'
    return
  }
  if (!bindForm.value.envId) {
    err.value = '请选择目标环境'
    return
  }
  const upload = bindForm.value.syncMode === 'upload'
  const sshCredIds = Array.isArray(bindForm.value.sshCredIds) ? bindForm.value.sshCredIds.filter(Boolean) : []
  if (!sshCredIds.length) {
    err.value = '请选择至少一台 SSH 主机'
    return
  }
  if (upload) {
    const gitUrl = String(bindForm.value.gitUrl || '').trim()
    if (!gitUrl) {
      err.value = '请填写完整仓库 URL'
      return
    }
    if (!/^(https?:\/\/.+\/.+|git@[^:]+:.+|ssh:\/\/.+\/.+)/i.test(gitUrl)) {
      err.value = '仓库 URL 须含路径，如 http://host/group/repo.git'
      return
    }
    if (!bindForm.value.gitCredId) {
      err.value = '请选择 Git 认证凭据'
      return
    }
    const remotePath = String(bindForm.value.remotePath || '').trim()
    if (remotePath && !remotePath.startsWith('/')) {
      err.value = '远端路径须为绝对路径（以 / 开头），或留空使用默认 /tmp/depman-时间'
      return
    }
    const remoteOwner = String(bindForm.value.remoteOwner || '').trim()
    if (remoteOwner && !/^[A-Za-z0-9_][A-Za-z0-9_-]*(?:[:.][A-Za-z0-9_][A-Za-z0-9_-]*)?$/.test(remoteOwner)) {
      err.value = '远端用户/属组格式：user、user:group 或 user.group（连接符仅 : 或 .）；留空默认 root:root'
      return
    }
  } else if (!String(bindForm.value.script || '').trim()) {
    err.value = '请填写发布脚本（或改用 Git 上传同步）'
    return
  }
  busy.value = true
  try {
    const body = {
      projectId: id.value,
      name: bindForm.value.name,
      envId: bindForm.value.envId,
      sshCredIds,
      gitCredId: upload ? bindForm.value.gitCredId : '',
      gitUrl: upload ? bindForm.value.gitUrl : '',
      gitRef: upload ? bindForm.value.gitRef || 'master' : '',
      syncMode: upload ? 'upload' : 'none',
      remotePath: upload ? String(bindForm.value.remotePath || '').trim() : '',
      remoteOwner: upload ? String(bindForm.value.remoteOwner || '').trim() : '',
      script: bindForm.value.script,
      workDir: bindForm.value.workDir
    }
    if (editingPeId.value) body.id = editingPeId.value
    await writeApi.upsertProjectEnv(body)
    showBind.value = false
    editingPeId.value = ''
    bindFromCopy.value = false
    await load()
  } catch (e) {
    err.value = e?.message || '保存失败'
  } finally {
    busy.value = false
  }
}

async function deploy(pe) {
  if (!canWrite.value) {
    router.push('/ops')
    return
  }
  busy.value = true
  err.value = ''
  try {
    const job = await writeApi.deploy(pe.id)
    pollJob(job.id)
  } catch (e) {
    err.value = e?.message || '发布失败'
  } finally {
    busy.value = false
  }
}

async function removeBind(pe) {
  if (!isSuper.value) return
  if (!confirm(`删除发布任务「${taskTitle(pe)}」？`)) return
  busy.value = true
  err.value = ''
  try {
    await writeApi.deleteProjectEnv(pe.id)
    if (historyPe.value?.id === pe.id) {
      showHistory.value = false
      historyPe.value = null
    }
    await load()
  } catch (e) {
    err.value = e?.message || '删除失败'
  } finally {
    busy.value = false
  }
}

async function openHistory(pe) {
  historyPe.value = pe
  showHistory.value = true
  historyExpanded.value = ''
  historyBusy.value = true
  err.value = ''
  try {
    const data = await readApi.projectEnvJobs(pe.id)
    historyItems.value = Array.isArray(data?.items) ? data.items : []
    historyTotal.value = Number(data?.totalCount) || historyItems.value.length
    historyKept.value = Number(data?.kept) || 30
    if (historyItems.value.length) {
      historyExpanded.value = historyItems.value[0].id
    }
  } catch (e) {
    err.value = e?.message || '加载历史失败'
    historyItems.value = []
  } finally {
    historyBusy.value = false
  }
}

function toggleHistoryItem(id) {
  historyExpanded.value = historyExpanded.value === id ? '' : id
}

function logTextOf(j) {
  const log = String(j?.logTail || '').trimEnd()
  const err = String(j?.error || '').trim()
  if (!err) return log
  if (!log) return err
  // 旧任务可能只把原因放在 error，而 logTail 非空时以前会被 UI 丢掉
  if (log.includes(err) || log.includes('[depman] ERROR:')) return log
  return `${log}\n[depman] ERROR: ${err}`
}

async function copyLog(key, text) {
  const t = String(text || '').trim()
  if (!t) return
  try {
    await copyText(t)
    copiedLogKey.value = key
    window.clearTimeout(copiedLogTimer)
    copiedLogTimer = window.setTimeout(() => {
      if (copiedLogKey.value === key) copiedLogKey.value = ''
    }, 5000)
  } catch {
    /* silent */
  }
}

function startDrawerResize(e, widthRef, draggingRef, minW = 420, maxW = 960) {
  e.preventDefault()
  draggingRef.value = true
  const startX = e.clientX
  const startW = widthRef.value
  const onMove = (ev) => {
    widthRef.value = Math.min(maxW, Math.max(minW, startW + (startX - ev.clientX)))
  }
  const onUp = () => {
    draggingRef.value = false
    window.removeEventListener('mousemove', onMove)
    window.removeEventListener('mouseup', onUp)
  }
  window.addEventListener('mousemove', onMove)
  window.addEventListener('mouseup', onUp)
}

function onHistoryResizeStart(e) {
  startDrawerResize(e, historyWidth, historyDragging, 360, 900)
}

function onBindResizeStart(e) {
  startDrawerResize(e, bindWidth, bindDragging, 420, 960)
}

let pollTimer = 0
function pollJob(jobId) {
  window.clearInterval(pollTimer)
  const tick = async () => {
    try {
      const j = await readApi.job(jobId)
      jobLog.value = j
      if (j.status === 'ok' || j.status === 'warn' || j.status === 'failed') {
        window.clearInterval(pollTimer)
        await load()
        if (showHistory.value && historyPe.value) {
          await openHistory(historyPe.value)
        }
      }
    } catch {
      window.clearInterval(pollTimer)
    }
  }
  tick()
  pollTimer = window.setInterval(tick, 1500)
}

onMounted(load)
watch(id, load)
// 登录/退出后重新拉列表，使任务过滤与「编辑」按钮和当前会话一致
watch(canWrite, () => {
  load()
})
onUnmounted(() => {
  window.clearInterval(pollTimer)
  window.clearTimeout(copiedLogTimer)
})
</script>

<template>
  <div>
    <div class="toolbar">
      <div>
        <h1>{{ project?.name || '项目' }}</h1>
        <p class="page-desc" :class="{ muted: !project?.description }">
          {{ project?.description || '（无描述）' }}
        </p>
      </div>
      <div class="actions">
        <button type="button" class="btn" @click="router.push('/')">返回</button>
        <button v-if="isSuper" type="button" class="btn" :disabled="busy || !project" @click="openEditProject">
          编辑项目
        </button>
        <button v-if="isSuper" type="button" class="btn btn-primary" @click="openBind(null)">添加发布任务</button>
      </div>
    </div>
    <p v-if="err" class="ops-msg is-err">{{ err }}</p>

    <div class="toolbar toolbar-start" style="margin-bottom:0.65rem">
      <strong>发布任务</strong>
      <span class="muted">每条任务独立配置；同一环境可有多条</span>
    </div>
    <div v-if="!bindings.length" class="empty">尚未添加发布任务</div>
    <div v-else class="capsule-grid capsule-grid-bind">
      <article v-for="pe in bindings" :key="pe.id" class="project-capsule project-capsule-bind">
        <button
          v-if="isSuper"
          type="button"
          class="capsule-copy"
          :disabled="busy"
          title="复制为新任务"
          @click="openCopyBind(pe)"
        >复制</button>
        <h2 class="capsule-title">{{ taskTitle(pe) }}</h2>
        <div class="capsule-body">
          <div class="capsule-meta">
            <span v-if="envName(pe.envId) !== taskTitle(pe)" class="capsule-env">{{ envName(pe.envId) }}</span>
            <time v-if="pe.lastDeployAt" class="capsule-time">{{ new Date(pe.lastDeployAt).toLocaleString('zh-CN', { hour12: false }) }}</time>
            <span v-else class="capsule-time capsule-time-empty">尚未发布</span>
          </div>
          <pre class="capsule-script">{{ taskSummary(pe) }}</pre>
        </div>
        <div class="capsule-foot capsule-actions">
          <div class="capsule-btns">
            <button type="button" class="btn btn-sm btn-primary" :disabled="busy" @click="deploy(pe)">发布</button>
            <button v-if="canEditProjectEnv(pe.id)" type="button" class="btn btn-sm" :disabled="busy" @click="openBind(pe)">编辑</button>
            <button
              type="button"
              class="btn btn-sm"
              :class="historyBtnClass(pe.lastStatus)"
              :disabled="historyBusy"
              :title="pe.lastStatus ? `上次：${statusLabel(pe.lastStatus)}` : '暂无发布记录'"
              @click="openHistory(pe)"
            >历史</button>
            <button v-if="isSuper" type="button" class="btn btn-sm btn-danger" :disabled="busy" @click="removeBind(pe)">删</button>
          </div>
          <span
            class="status-pill"
            :class="hasStatus(pe.lastStatus) ? statusClass(pe.lastStatus) : 'status-idle'"
          >{{ hasStatus(pe.lastStatus) ? statusLabel(pe.lastStatus) : '未发布' }}</span>
        </div>
      </article>
    </div>

    <div v-if="jobLog" class="panel" style="margin-top:1rem">
      <div class="toolbar toolbar-start">
        <strong>{{ jobLogHeading }}</strong>
        <span class="status-pill" :class="statusClass(jobLog.status)">{{ statusLabel(jobLog.status) }}</span>
        <span class="muted">{{ jobLog.id }}</span>
      </div>
      <div class="log-copy-wrap">
        <div class="log-box">{{ logTextOf(jobLog) || '（等待输出…）' }}</div>
        <button
          v-if="logTextOf(jobLog)"
          type="button"
          class="log-copy"
          :class="{ 'is-copied': copiedLogKey === 'live' }"
          @click="copyLog('live', logTextOf(jobLog))"
        >{{ copiedLogKey === 'live' ? '已复制' : '复制' }}</button>
      </div>
    </div>

    <div v-if="showHistory" class="drawer-mask" @click.self="showHistory = false">
      <div
        class="drawer drawer-history"
        :style="{ width: `min(${historyWidth}px, 100%)` }"
      >
        <div
          class="drawer-resize"
          :class="{ 'is-dragging': historyDragging }"
          title="拖动调整宽度"
          @mousedown="onHistoryResizeStart"
        />
        <div class="drawer-head">
          <div>
            <h2 style="margin:0;font-size:1.1rem">发布历史</h2>
            <p class="muted" style="margin:0.25rem 0 0;font-size:12px">
              {{ historyPe ? taskTitle(historyPe) : '' }}
              <template v-if="historyPe"> · {{ envName(historyPe.envId) }}</template>
              · 累计 {{ historyTotal }} 次
              · 保留最近 {{ historyKept }} 次输出
            </p>
          </div>
          <button type="button" class="btn btn-sm" @click="showHistory = false">关闭</button>
        </div>
        <p v-if="historyBusy" class="muted">加载中…</p>
        <div v-else-if="!historyItems.length" class="empty">暂无发布记录</div>
        <div v-else class="history-list">
          <div v-for="j in historyItems" :key="j.id" class="history-item">
            <div class="toolbar history-item-head" @click="toggleHistoryItem(j.id)">
              <span class="status-pill" :class="j.status">{{ statusLabel(j.status) }}</span>
              <span class="muted">{{ j.finishedAt || j.createdAt ? new Date(j.finishedAt || j.createdAt).toLocaleString('zh-CN', { hour12: false }) : '' }}</span>
              <span class="muted" style="margin-left:auto;font-size:12px">{{ historyExpanded === j.id ? '收起' : '展开' }}</span>
            </div>
            <div v-if="historyExpanded === j.id" class="log-copy-wrap">
              <div class="log-box">{{ logTextOf(j) || '（无输出）' }}</div>
              <button
                v-if="logTextOf(j)"
                type="button"
                class="log-copy"
                :class="{ 'is-copied': copiedLogKey === j.id }"
                @click.stop="copyLog(j.id, logTextOf(j))"
              >{{ copiedLogKey === j.id ? '已复制' : '复制' }}</button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <div v-if="showProjectEdit" class="drawer-mask" @click.self="showProjectEdit = false">
      <div class="drawer">
        <div class="drawer-head">
          <h2 style="margin:0;font-size:1.1rem">编辑项目</h2>
          <button type="button" class="btn btn-sm" @click="showProjectEdit = false">关闭</button>
        </div>
        <div class="form-row">
          <label>名称</label>
          <input v-model="projectForm.name" placeholder="项目名" />
        </div>
        <div class="form-row">
          <label>描述</label>
          <textarea v-model="projectForm.description" rows="3" placeholder="可选" />
        </div>
        <div class="actions" style="justify-content:space-between;width:100%">
          <button type="button" class="btn btn-danger" :disabled="busy" @click="removeProject">删除项目</button>
          <button type="button" class="btn btn-primary" :disabled="busy" @click="saveProject">保存</button>
        </div>
      </div>
    </div>

    <div v-if="showBind" class="drawer-mask" @click.self="showBind = false">
      <div
        class="drawer drawer-edit"
        :style="{ width: `min(${bindWidth}px, 100%)` }"
      >
        <div
          class="drawer-resize"
          :class="{ 'is-dragging': bindDragging }"
          title="拖动调整宽度"
          @mousedown="onBindResizeStart"
        />
        <div class="drawer-head">
          <h2 style="margin:0;font-size:1.1rem">
            {{ editingPeId ? '编辑发布任务' : bindFromCopy ? '复制发布任务' : '添加发布任务' }}
          </h2>
          <button type="button" class="btn btn-sm" @click="showBind = false">关闭</button>
        </div>
        <p v-if="bindFromCopy" class="muted form-hint" style="margin:0 0 0.75rem">
          已预填来源配置；请确认名称后保存为新任务。
        </p>
        <div class="form-row">
          <label>名称</label>
          <input v-model="bindForm.name" placeholder="如：API 发布 / Web 回滚" />
        </div>
        <div class="form-row">
          <label>目标环境</label>
          <select v-model="bindForm.envId" @change="onBindEnvChange">
            <option value="">选择环境</option>
            <option v-for="e in envs" :key="e.id" :value="e.id">{{ e.name }} ({{ e.kind }})</option>
          </select>
        </div>
        <div class="form-row">
          <label>SSH 主机</label>
          <div class="ssh-host-picker">
            <template v-if="!bindForm.envId">
              <p class="muted form-hint" style="margin:0">请先选择目标环境</p>
            </template>
            <template v-else>
              <div class="ssh-host-toolbar">
                <button type="button" class="btn btn-sm" @click="selectAllSshHosts">全选</button>
                <button type="button" class="btn btn-sm" @click="clearSshHosts">清空</button>
                <span class="muted">已选 {{ bindForm.sshCredIds.length }} / {{ bindEnvSshHosts.length }}</span>
              </div>
              <label v-for="c in bindEnvSshHosts" :key="c.id" class="ssh-host-item">
                <input v-model="bindForm.sshCredIds" type="checkbox" :value="c.id" />
                <span>{{ sshHostLabel(c) }}</span>
              </label>
              <p v-if="!bindEnvSshHosts.length" class="muted form-hint" style="margin:0">
                该环境暂无 SSH 主机，请先在「环境」中添加
              </p>
            </template>
          </div>
          <p class="muted form-hint">默认全选；可取消部分。公共无主机凭据不在此列出。</p>
        </div>
        <div class="form-row">
          <label>同步模式</label>
          <select v-model="bindForm.syncMode">
            <option value="none">仅 SSH 脚本</option>
            <option value="upload">Git 拉取 → SFTP 上传</option>
          </select>
        </div>
        <template v-if="syncUpload">
          <div class="form-row">
            <label>仓库 URL</label>
            <input
              v-model="bindForm.gitUrl"
              placeholder="http://gitlab.example.com/group/repo.git"
            />
          </div>
          <div class="form-row">
            <label>Git 认证</label>
            <select v-model="bindForm.gitCredId">
              <option value="">选择认证凭据</option>
              <option v-for="c in bindGitCreds" :key="c.id" :value="c.id">
                {{ c.envId ? '[环境] ' : '[公共] ' }}{{ c.name }} · {{ c.host }}
              </option>
            </select>
          </div>
          <p class="muted form-hint">认证可选公共 Git 账号；仓库地址在上方单独填写。</p>
          <div class="form-grid form-grid-controls">
            <div class="form-row">
              <label>分支 / Tag</label>
              <input v-model="bindForm.gitRef" placeholder="master" />
            </div>
            <div class="form-row">
              <label>远端路径</label>
              <input v-model="bindForm.remotePath" placeholder="留空 → /tmp/depman-时间戳" />
            </div>
          </div>
          <p class="muted form-hint">留空则每次发布使用 /tmp/depman-时间戳。</p>
          <div class="form-grid form-grid-controls">
            <div class="form-row">
              <label>远端用户 / 属组</label>
              <input
                v-model="bindForm.remoteOwner"
                placeholder="留空 → root:root；如 userroot 或 userroot:userroot"
              />
            </div>
            <div class="form-row">
              <label>工作目录</label>
              <input
                v-model="bindForm.workDir"
                placeholder="脚本 cd 目录（可空）"
              />
            </div>
          </div>
          <p class="muted form-hint">
            连接符仅 : 或 .；单段表示用户=属组；留空按 root:root。目录不可写时会 sudo 准备；最终 chown 非 root 会话须免密 sudo。
          </p>
        </template>
        <div v-else class="form-row">
          <label>工作目录</label>
          <input v-model="bindForm.workDir" placeholder="/opt/app" />
        </div>
        <div class="form-row">
          <label>发布脚本{{ syncUpload ? '（可选）' : '' }}</label>
          <textarea
            v-model="bindForm.script"
            class="script-textarea"
            :rows="scriptRows"
            :placeholder="syncUpload ? '同步完成后在远端执行；可留空' : 'bash 命令'"
          />
          <p v-if="syncUpload" class="muted form-hint">同步后会导出 gitdir，脚本中可写 cd "$gitdir" 等引用远端路径。</p>
        </div>
        <div class="actions">
          <button type="button" class="btn btn-primary" :disabled="busy" @click="saveBind">保存</button>
        </div>
      </div>
    </div>
  </div>
</template>
