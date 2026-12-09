<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { readApi, writeApi } from '../api'
import { canWrite, isSuper, remainingSec, fmtBeijing, login, logout, useOpsAuth } from '../stores/opsAuth'
import { copyText } from '../utils/clipboard'

const { state } = useOpsAuth()
const key = ref('')
const msg = ref('')
const msgOk = ref(null)
const scoped = ref([])
const projects = ref([])
const tasks = ref([])
/** 与后端 store.NormalizeScopedTTLHours 一致：默认 1h，最长半年（30 天×6） */
const SCOPED_TTL_DEFAULT = 1
const SCOPED_TTL_DEFAULT_UNIT = 'h'
const SCOPED_TTL_MAX_HOURS = 6 * 30 * 24 // 4320
const TTL_UNIT_HOURS = { h: 1, d: 24, w: 24 * 7, m: 24 * 30 }

function emptyIssueForm() {
  return { label: '', ttlValue: SCOPED_TTL_DEFAULT, ttlUnit: SCOPED_TTL_DEFAULT_UNIT, projectEnvIds: [] }
}

const issue = ref(emptyIssueForm())
const issuedPlain = ref('')
const issueBusy = ref(false)
const issueErr = ref('')
/** @type {import('vue').Ref<string>} */
const copiedScopedId = ref('')
let copiedScopedTimer = 0

function ttlUnitMax(unit) {
  const per = TTL_UNIT_HOURS[unit] || TTL_UNIT_HOURS.h
  return Math.floor(SCOPED_TTL_MAX_HOURS / per)
}

function normalizeIssueTTLValue(raw, unit = issue.value.ttlUnit) {
  const n = Number(raw)
  const max = ttlUnitMax(unit)
  if (!Number.isFinite(n) || n <= 0) return SCOPED_TTL_DEFAULT
  if (n > max) return max
  return Math.floor(n)
}

function issueTTLHours() {
  const unit = issue.value.ttlUnit in TTL_UNIT_HOURS ? issue.value.ttlUnit : SCOPED_TTL_DEFAULT_UNIT
  const value = normalizeIssueTTLValue(issue.value.ttlValue, unit)
  issue.value.ttlValue = value
  issue.value.ttlUnit = unit
  const hours = value * TTL_UNIT_HOURS[unit]
  if (hours > SCOPED_TTL_MAX_HOURS) return SCOPED_TTL_MAX_HOURS
  return hours
}

function onTTLUnitChange() {
  issue.value.ttlValue = normalizeIssueTTLValue(issue.value.ttlValue, issue.value.ttlUnit)
}

const expiryText = computed(() => {
  if (!canWrite.value || !state.expiresAt) return ''
  const mins = Math.max(0, Math.ceil(remainingSec() / 60))
  const role = state.session?.label || (isSuper.value ? '超管' : '可写')
  return `${role} · 有效期至 ${fmtBeijing(state.expiresAt)}（剩余 ${mins} 分钟）`
})

const expiryWarn = computed(() => canWrite.value && remainingSec() < 5 * 60)

const tasksByProject = computed(() => {
  /** @type {Record<string, any[]>} */
  const map = {}
  for (const t of tasks.value) {
    const pid = t.projectId || ''
    if (!map[pid]) map[pid] = []
    map[pid].push(t)
  }
  return map
})

function tasksOf(projectId) {
  const list = tasksByProject.value[projectId] || []
  return list.slice().sort((a, b) => String(a.name || '').localeCompare(String(b.name || ''), 'zh'))
}

function taskTitle(t) {
  return t?.name || t?.id || '发布任务'
}

function projectChecked(projectId) {
  const list = tasksOf(projectId)
  if (!list.length) return false
  return list.every((t) => issue.value.projectEnvIds.includes(t.id))
}

function projectIndeterminate(projectId) {
  const list = tasksOf(projectId)
  if (!list.length) return false
  const n = list.filter((t) => issue.value.projectEnvIds.includes(t.id)).length
  return n > 0 && n < list.length
}

function toggleProject(projectId, checked) {
  const list = tasksOf(projectId)
  const ids = new Set(issue.value.projectEnvIds)
  if (checked) {
    for (const t of list) ids.add(t.id)
  } else {
    for (const t of list) ids.delete(t.id)
  }
  issue.value.projectEnvIds = [...ids]
  if (ids.size) issueErr.value = ''
}

function toggleTask(taskId, checked) {
  const ids = new Set(issue.value.projectEnvIds)
  if (checked) ids.add(taskId)
  else ids.delete(taskId)
  issue.value.projectEnvIds = [...ids]
  if (ids.size) issueErr.value = ''
}

function onProjectChange(projectId, e) {
  toggleProject(projectId, e.target.checked)
}

function onTaskChange(taskId, e) {
  toggleTask(taskId, e.target.checked)
}

async function submit() {
  const k = String(key.value || '').trim()
  if (!k || state.busy) return
  msg.value = ''
  msgOk.value = null
  try {
    await login(k)
    key.value = ''
    await loadScoped()
  } catch {
    /* silent */
  }
}

function onLogout() {
  logout()
  scoped.value = []
  projects.value = []
  tasks.value = []
  issue.value = emptyIssueForm()
  issuedPlain.value = ''
  issueErr.value = ''
  issueBusy.value = false
  msg.value = ''
  msgOk.value = null
}

async function loadScoped() {
  if (!isSuper.value) {
    scoped.value = []
    projects.value = []
    tasks.value = []
    return
  }
  try {
    const [sk, p, pe] = await Promise.all([
      readApi.scopedKeys(),
      readApi.projects(),
      readApi.projectEnvs()
    ])
    scoped.value = Array.isArray(sk?.items) ? sk.items : []
    projects.value = Array.isArray(p?.items) ? p.items : []
    tasks.value = Array.isArray(pe?.items) ? pe.items : []
    // 去掉已不存在的任务勾选，避免签发幽灵 ID
    const alive = new Set(tasks.value.map((t) => t.id))
    issue.value.projectEnvIds = issue.value.projectEnvIds.filter((id) => alive.has(id))
  } catch {
    scoped.value = []
    projects.value = []
    tasks.value = []
  }
}

async function createScoped() {
  if (issueBusy.value) return
  issuedPlain.value = ''
  issueErr.value = ''
  if (!issue.value.projectEnvIds.length) {
    issueErr.value = '请至少选择一个发布任务'
    return
  }
  const ttlHours = issueTTLHours()
  issueBusy.value = true
  try {
    const k = await writeApi.createScopedKey({
      label: String(issue.value.label || '').trim(),
      ttlHours,
      projectEnvIds: [...issue.value.projectEnvIds]
    })
    issuedPlain.value = k?.plainKey || ''
    // 任务勾选清空；标签与有效时间保留（已手动改过的时长在连签时继续用）
    issue.value.projectEnvIds = []
    await loadScoped()
  } catch (e) {
    issueErr.value = e?.message || '签发失败'
  } finally {
    issueBusy.value = false
  }
}

async function copyScoped(id) {
  try {
    const data = await writeApi.scopedKeyPlain(id)
    const plain = String(data?.plainKey || '').trim()
    if (!plain) return
    await copyText(plain)
    copiedScopedId.value = id
    window.clearTimeout(copiedScopedTimer)
    copiedScopedTimer = window.setTimeout(() => {
      if (copiedScopedId.value === id) copiedScopedId.value = ''
    }, 5000)
  } catch {
    /* silent */
  }
}

async function removeScoped(id) {
  if (!confirm('撤销该项目管理 key？')) return
  try {
    await writeApi.deleteScopedKey(id)
    await loadScoped()
  } catch (e) {
    msg.value = e?.message || '撤销失败'
    msgOk.value = false
  }
}

function scopeSummary(k) {
  const n = Array.isArray(k?.projectEnvIds) ? k.projectEnvIds.length : 0
  if (n > 0) return `${n} 个任务（签发快照）`
  const np = Array.isArray(k?.projectIds) ? k.projectIds.length : 0
  const ne = Array.isArray(k?.envIds) ? k.envIds.length : 0
  // 无任务快照的旧 key：任务级操作已失效，需重新签发
  if (np || ne) return `旧范围（需重签）· ${np} 项目 / ${ne} 环境`
  return '—'
}

async function copyIssuedPlain() {
  const plain = String(issuedPlain.value || '').trim()
  if (!plain) return
  try {
    await copyText(plain)
  } catch {
    /* silent */
  }
}

watch(isSuper, (v) => {
  if (v) loadScoped()
})

onMounted(() => {
  if (isSuper.value) loadScoped()
})

onUnmounted(() => {
  window.clearTimeout(copiedScopedTimer)
})
</script>

<template>
  <div>
    <div v-if="!canWrite" class="ops-login-center">
      <div class="toolbar toolbar-start ops-login-row">
        <input
          v-model="key"
          type="text"
          class="ops-key-input"
          autocomplete="off"
          spellcheck="false"
          @keydown.enter.prevent="submit"
        />
        <button type="button" class="btn btn-primary" :disabled="state.busy" @click="submit">
          {{ state.busy ? '…' : '登录' }}
        </button>
      </div>
    </div>

    <template v-else>
      <div class="panel ops-panel">
        <p class="notice ops-ok">{{ state.session?.label || (isSuper ? '超管' : '可写') }}</p>
        <p class="muted ops-expiry" :class="{ 'is-warn': expiryWarn }">{{ expiryText }}</p>
        <div class="toolbar toolbar-start">
          <button type="button" class="btn" @click="onLogout">退出</button>
        </div>
        <p v-if="msg" class="ops-msg" :class="{ 'is-ok': msgOk === true, 'is-err': msgOk === false }">{{ msg }}</p>
      </div>

      <div v-if="isSuper" class="panel panel-issue">
        <div class="toolbar">
          <div>
            <h2 style="margin:0;font-size:1.05rem">签发项目管理 key</h2>
            <p class="muted" style="margin:0.25rem 0 0">
              勾选项目会自动勾选其下子任务，也可再手动增减子任务。权限以签发时勾选的任务为准，有效期内不因后续增删任务自动变更。
            </p>
          </div>
        </div>
        <div class="form-grid form-grid-controls issue-meta">
          <div class="form-row">
            <label>标签</label>
            <input v-model="issue.label" placeholder="可选，默认「项目管理」" />
          </div>
          <div class="form-row">
            <label>有效时间</label>
            <div class="issue-ttl-wrap">
              <input
                v-model.number="issue.ttlValue"
                class="issue-ttl-input"
                type="number"
                :min="1"
                :max="ttlUnitMax(issue.ttlUnit)"
                :placeholder="String(SCOPED_TTL_DEFAULT)"
                @change="issue.ttlValue = normalizeIssueTTLValue(issue.ttlValue)"
                @blur="issue.ttlValue = normalizeIssueTTLValue(issue.ttlValue)"
              />
              <select v-model="issue.ttlUnit" class="issue-ttl-unit" @change="onTTLUnitChange">
                <option value="h">小时</option>
                <option value="d">日</option>
                <option value="w">周</option>
                <option value="m">月</option>
              </select>
            </div>
          </div>
        </div>
        <p class="muted form-hint">默认 {{ SCOPED_TTL_DEFAULT }} 小时；可改单位，最长半年（6 个月）。</p>
        <div class="form-row">
          <label>项目 / 任务（可多选）</label>
          <div v-if="!projects.length" class="muted">暂无项目</div>
          <div v-else class="scope-tree">
            <div v-for="p in projects" :key="p.id" class="scope-project">
              <label class="scope-project-head">
                <input
                  type="checkbox"
                  :checked="projectChecked(p.id)"
                  :disabled="!tasksOf(p.id).length"
                  :ref="(el) => el && (el.indeterminate = projectIndeterminate(p.id))"
                  @change="onProjectChange(p.id, $event)"
                />
                <span>{{ p.name }}</span>
                <span class="muted scope-count">{{ tasksOf(p.id).length }} 个任务</span>
              </label>
              <div v-if="tasksOf(p.id).length" class="scope-tasks">
                <label v-for="t in tasksOf(p.id)" :key="t.id" class="scope-task">
                  <input
                    type="checkbox"
                    :checked="issue.projectEnvIds.includes(t.id)"
                    @change="onTaskChange(t.id, $event)"
                  />
                  <span>{{ taskTitle(t) }}</span>
                </label>
              </div>
              <p v-else class="muted form-hint scope-empty">该项目暂无发布任务</p>
            </div>
          </div>
          <p class="muted form-hint">已选 {{ issue.projectEnvIds.length }} 个任务（签发后新增任务不会自动纳入）</p>
        </div>
        <p v-if="issueErr" class="ops-msg is-err">{{ issueErr }}</p>
        <div class="actions" style="margin-top:0.5rem">
          <button type="button" class="btn btn-primary" :disabled="issueBusy" @click="createScoped">
            {{ issueBusy ? '签发中…' : '签发' }}
          </button>
        </div>
        <div v-if="issuedPlain" class="issued-plain">
          <code>{{ issuedPlain }}</code>
          <button type="button" class="btn btn-sm" @click="copyIssuedPlain">复制</button>
        </div>

        <table class="data" style="margin-top:1rem">
          <thead>
            <tr>
              <th>标签</th>
              <th>hint</th>
              <th>范围</th>
              <th>过期</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="k in scoped" :key="k.id">
              <td>{{ k.label }}</td>
              <td><code>{{ k.keyHint }}</code></td>
              <td class="muted">{{ scopeSummary(k) }}</td>
              <td>{{ new Date(k.expiresAt).toLocaleString('zh-CN', { hour12: false }) }}</td>
              <td class="actions">
                <button
                  type="button"
                  class="btn btn-sm btn-quiet btn-copy-toggle"
                  :class="{ 'is-copied': copiedScopedId === k.id }"
                  @click="copyScoped(k.id)"
                >{{ copiedScopedId === k.id ? '已复制' : '复制' }}</button>
                <button type="button" class="btn btn-sm btn-quiet btn-danger" @click="removeScoped(k.id)">撤销</button>
              </td>
            </tr>
            <tr v-if="!scoped.length">
              <td colspan="5" class="muted">暂无作用域 key</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </div>
</template>
