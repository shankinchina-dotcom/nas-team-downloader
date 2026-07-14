<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { api, clearToken, FileAsset, Quota, Resource, setToken, Task, User } from './api'
import {
  formatResolverStatus,
  formatResolverUpdate,
  formatResolverUpdateError,
  ResolverStatus,
  ResolverUpdate,
  startResolverStatusLoad
} from './resolverStatus'
import { channelLabel, clearableTaskCount, filterTasksByPlatform, taskChannelOptions } from './taskChannels'
import { LIST_DISPLAY_LIMIT, listLimitHint } from './listLimits'
import { createTaskPoller } from './taskPolling'
import PlatformIcon from './components/PlatformIcon.vue'

// 平台品牌色与图标名（填充到 task-channels tab 与按钮）
const platformMeta: Record<string, { icon: string; color: string }> = {
  all: { icon: '', color: '#8ca8c6' },
  xhs: { icon: 'xhs', color: '#FF2442' },
  douyin: { icon: 'douyin', color: '#FE2C55' },
  wechat: { icon: 'wechat', color: '#07C160' },
  bilibili: { icon: 'bilibili', color: '#FB7299' },
  direct: { icon: '', color: '#8ca8c6' }
}

// 小红书运营子平台（XHS_ALL_IN_ONE）独立端口，点击在新标签打开：本机跳 localhost:7788，NAS 跳 NAS-IP:7788。
const XHS_AIO_PORT = 7788
function openXhs() {
  window.open(`${location.protocol}//${location.hostname}:${XHS_AIO_PORT}`, '_blank', 'noopener')
}

const user = ref<User | null>(null)
const username = ref('')
const password = ref('')
const invite = ref('')
const authMode = ref<'login' | 'register'>('login')
const links = ref('')
const resources = ref<Resource[]>([])
const tasks = ref<Task[]>([])
const files = ref<FileAsset[]>([])
const quota = ref<Quota>({ usedBytes: 0, quotaBytes: 0 })
const message = ref('')
const busy = ref(false)
const inviteCode = ref('')
const ruleStatus = ref('')
const douyinResolver = ref<ResolverStatus | null>(null)
const douyinResolverUpdate = ref('')
const checkingResolverUpdate = ref(false)
const selectedTaskPlatform = ref('all')
const clearingTasks = ref(false)
const selectedFileIds = ref<Set<number>>(new Set())
const filePage = ref(1)
const filePageSize = 10
const deletingFiles = ref(false)
const downloadingBatch = ref(false)
let refreshRequest: Promise<void> | null = null

const isAdmin = computed(() => user.value?.role === 'admin')
const hasActiveTasks = computed(() => tasks.value.some(task => ['queued', 'running'].includes(task.status)))
const taskChannels = computed(() =>
  taskChannelOptions(tasks.value).map(ch => {
    const meta = platformMeta[ch.value] || { icon: '', color: '#8ca8c6' }
    return { ...ch, icon: meta.icon, color: meta.color }
  })
)
const visibleTasks = computed(() => filterTasksByPlatform(tasks.value, selectedTaskPlatform.value))
const currentClearableTaskCount = computed(() => clearableTaskCount(tasks.value, selectedTaskPlatform.value))
const tasksListHint = computed(() => listLimitHint(tasks.value.length, LIST_DISPLAY_LIMIT))
const filesListHint = computed(() => listLimitHint(files.value.length, LIST_DISPLAY_LIMIT))
const usagePercent = computed(() => {
  if (quota.value.quotaBytes === 0) return 0
  return Math.min(100, (quota.value.usedBytes / quota.value.quotaBytes) * 100)
})
const usageClass = computed(() => {
  const pct = usagePercent.value
  if (pct >= 90) return 'danger'
  if (pct >= 70) return 'warning'
  return 'safe'
})
const fileTotalPages = computed(() => Math.max(1, Math.ceil(files.value.length / filePageSize)))
const pagedFiles = computed(() => {
  const start = (filePage.value - 1) * filePageSize
  return files.value.slice(start, start + filePageSize)
})
const allPageSelected = computed(() =>
  pagedFiles.value.length > 0 && pagedFiles.value.every(f => selectedFileIds.value.has(f.id))
)
const hasSelection = computed(() => selectedFileIds.value.size > 0)
const douyinResolverStatusText = computed(() =>
  douyinResolver.value ? formatResolverStatus(douyinResolver.value) : '抖音解析器未检查'
)
const douyinResolverUpdateText = computed(() => douyinResolverUpdate.value || '解析器更新未检查')
const taskPoller = createTaskPoller(async () => {
  await loadDashboard()
  return hasActiveTasks.value
})

onMounted(() => {
  void refresh()
})

onBeforeUnmount(() => {
  taskPoller.stop()
})

async function login() {
  busy.value = true
  message.value = ''
  try {
    const path = authMode.value === 'login' ? '/api/auth/login' : '/api/auth/register'
    const body = authMode.value === 'login'
      ? { username: username.value, password: password.value }
      : { username: username.value, password: password.value, invite: invite.value }
    const res = await api<{ token: string; user: User }>(path, {
      method: 'POST',
      body: JSON.stringify(body)
    })
    setToken(res.token)
    user.value = res.user
    await refresh()
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    busy.value = false
  }
}

function logout() {
  taskPoller.stop()
  clearToken()
  user.value = null
  resources.value = []
  tasks.value = []
  files.value = []
  douyinResolver.value = null
  douyinResolverUpdate.value = ''
}

async function parseLinks() {
  busy.value = true
  message.value = ''
  try {
    const input = links.value.split('\n').map(item => item.trim()).filter(Boolean)
    resources.value = await api<Resource[]>('/api/links/parse', {
      method: 'POST',
      body: JSON.stringify({ links: input })
    })
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    busy.value = false
  }
}

async function createBatch() {
  busy.value = true
  message.value = ''
  try {
    await api('/api/batches', {
      method: 'POST',
      body: JSON.stringify({ rawInput: links.value, resources: resources.value })
    })
    resources.value = []
    links.value = ''
    await refresh()
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    busy.value = false
  }
}

async function refresh() {
  try {
    startResolverStatusLoad(
      () => api<ResolverStatus>('/api/resolvers/douyin/status'),
      status => { douyinResolver.value = status }
    )
    await loadDashboard()
    taskPoller.update(hasActiveTasks.value)
  } catch {
    // Ignore unauthenticated startup refresh.
  }
}

async function loadDashboard() {
  if (!refreshRequest) {
    refreshRequest = Promise.all([
      api<Task[]>('/api/tasks'),
      api<FileAsset[]>('/api/files'),
      api<Quota>('/api/quota')
    ]).then(([nextTasks, nextFiles, nextQuota]) => {
      tasks.value = nextTasks
      files.value = nextFiles
      quota.value = nextQuota
    }).finally(() => {
      refreshRequest = null
    })
  }
  await refreshRequest
}

async function cancelTask(task: Task) {
  await api(`/api/tasks/${task.id}/cancel`, { method: 'POST', body: '{}' })
  await refresh()
}

async function clearTasks() {
  const count = currentClearableTaskCount.value
  if (count === 0) return
  const platform = selectedTaskPlatform.value
  const label = platform === 'all' ? '全部渠道' : channelLabel(platform)
  if (!window.confirm(`确认清空${label}的 ${count} 条已结束任务记录？\n文件库和视频文件会保留。`)) return

  clearingTasks.value = true
  message.value = ''
  try {
    await api('/api/tasks/clear', {
      method: 'POST',
      body: JSON.stringify({ platform: platform === 'all' ? '' : platform })
    })
    selectedTaskPlatform.value = 'all'
    await refresh()
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    clearingTasks.value = false
  }
}

async function createInvite() {
  const res = await api<{ code: string }>('/api/invites', { method: 'POST', body: '{}' })
  inviteCode.value = res.code
}

async function checkRules() {
  const res = await api<{ currentVersion: string; remoteVersion: string; hasUpdate: boolean }>('/api/rules/check-update', { method: 'POST', body: '{}' })
  ruleStatus.value = res.hasUpdate ? `发现新规则 ${res.remoteVersion}` : `规则已是最新 ${res.currentVersion}`
}

async function updateRules() {
  const res = await api<{ remoteVersion: string }>('/api/rules/update', { method: 'POST', body: '{}' })
  ruleStatus.value = `已更新到 ${res.remoteVersion}`
}

async function checkResolverUpdate() {
  checkingResolverUpdate.value = true
  message.value = ''
  try {
    const res = await api<ResolverUpdate>('/api/resolvers/douyin/check-update', { method: 'POST', body: '{}' })
    douyinResolverUpdate.value = formatResolverUpdate(res)
  } catch (err) {
    douyinResolverUpdate.value = formatResolverUpdateError(err)
    message.value = errorMessage(err)
  } finally {
    checkingResolverUpdate.value = false
  }
}

async function downloadFile(file: FileAsset) {
  message.value = ''
  try {
    const res = await api<{ url: string }>(`/api/files/${file.id}/download-link`, { method: 'POST', body: '{}' })
    const link = document.createElement('a')
    link.href = res.url
    link.download = safeDownloadName(file)
    document.body.appendChild(link)
    link.click()
    link.remove()
  } catch (err) {
    message.value = errorMessage(err)
  }
}

async function deleteFile(file: FileAsset) {
  message.value = ''
  try {
    await api(`/api/files/${file.id}/delete`, { method: 'POST', body: '{}' })
    selectedFileIds.value.delete(file.id)
    selectedFileIds.value = new Set(selectedFileIds.value)
    await refresh()
  } catch (err) {
    message.value = errorMessage(err)
  }
}

function toggleFileSelection(id: number) {
  const next = new Set(selectedFileIds.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  selectedFileIds.value = next
}

function toggleAllPage() {
  const next = new Set(selectedFileIds.value)
  const allSelected = allPageSelected.value
  for (const f of pagedFiles.value) {
    if (allSelected) next.delete(f.id)
    else next.add(f.id)
  }
  selectedFileIds.value = next
}

async function batchDeleteFiles() {
  const count = selectedFileIds.value.size
  if (count === 0) return
  if (!window.confirm(`确认删除选中的 ${count} 个文件？此操作不可撤销。`)) return
  deletingFiles.value = true
  message.value = ''
  try {
    await api('/api/files/batch-delete', {
      method: 'POST',
      body: JSON.stringify({ ids: Array.from(selectedFileIds.value) })
    })
    selectedFileIds.value = new Set()
    if (filePage.value > fileTotalPages.value) filePage.value = fileTotalPages.value
    await refresh()
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    deletingFiles.value = false
  }
}

async function batchDownloadFiles() {
  const ids = Array.from(selectedFileIds.value)
  if (ids.length === 0) return
  downloadingBatch.value = true
  message.value = ''
  try {
    for (const id of ids) {
      const file = files.value.find(f => f.id === id)
      if (!file) continue
      const res = await api<{ url: string }>(`/api/files/${file.id}/download-link`, { method: 'POST', body: '{}' })
      const link = document.createElement('a')
      link.href = res.url
      link.download = safeDownloadName(file)
      document.body.appendChild(link)
      link.click()
      link.remove()
      // Brief delay between downloads so the browser doesn't block them.
      await new Promise(r => setTimeout(r, 300))
    }
  } catch (err) {
    message.value = errorMessage(err)
  } finally {
    downloadingBatch.value = false
  }
}

function goToFilePage(page: number) {
  filePage.value = Math.max(1, Math.min(page, fileTotalPages.value))
}

function safeDownloadName(file: FileAsset) {
  const withExt = ensureFileExtension(file.fileName || 'download', file.contentType)
  const safe = withExt.replace(/[\\/:*?"<>|\x00-\x1f\x7f]/g, '_').replace(/[ ._]+$/g, '')
  return safe || 'download'
}

function ensureFileExtension(name: string, contentType: string) {
  if (/\.[A-Za-z0-9]{1,8}$/.test(name)) return name
  const extensions: Record<string, string> = {
    'video/mp4': '.mp4',
    'video/webm': '.webm',
    'video/quicktime': '.mov',
    'audio/mpeg': '.mp3',
    'audio/mp4': '.m4a',
    'image/jpeg': '.jpg',
    'image/png': '.png',
    'application/vnd.apple.mpegurl': '.m3u8'
  }
  return name + (extensions[contentType] || '')
}

function formatBytes(value: number) {
  if (!value) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let size = value
  let index = 0
  while (size >= 1024 && index < units.length - 1) {
    size /= 1024
    index++
  }
  return `${size.toFixed(index === 0 ? 0 : 1)} ${units[index]}`
}

function errorMessage(err: unknown) {
  return err instanceof Error ? err.message : String(err)
}
</script>

<template>
  <main class="shell">
    <section class="topbar">
      <div>
        <p class="eyebrow">NAS Resource Console</p>
        <h1>团队资源下载管理台</h1>
      </div>
      <div v-if="user" class="account">
        <span>{{ user.username }} · {{ user.role }}</span>
        <button @click="logout">退出</button>
      </div>
    </section>

    <section v-if="!user" class="auth-panel">
      <div class="panel intro">
        <p class="eyebrow">Private NAS</p>
        <h2>登录后提交公开视频链接，由 NAS 解析并下载。</h2>
      </div>
      <form class="panel form" @submit.prevent="login">
        <div class="segmented">
          <button type="button" :class="{ active: authMode === 'login' }" @click="authMode = 'login'">登录</button>
          <button type="button" :class="{ active: authMode === 'register' }" @click="authMode = 'register'">邀请码注册</button>
        </div>
        <label>用户名<input v-model="username" autocomplete="username"></label>
        <label>密码<input v-model="password" type="password" autocomplete="current-password"></label>
        <label v-if="authMode === 'register'">邀请码<input v-model="invite"></label>
        <button class="primary" :disabled="busy">{{ busy ? '处理中' : '进入控制台' }}</button>
        <p v-if="message" class="error">{{ message }}</p>
      </form>
    </section>

    <template v-else>
      <section class="stats">
        <div class="stat"><span>解析候选</span><strong>{{ resources.length }}</strong></div>
        <div class="stat">
          <span>任务数</span>
          <strong>{{ tasks.length }}</strong>
          <small v-if="tasksListHint" class="list-limit-hint">{{ tasksListHint }}</small>
        </div>
        <div class="stat">
          <span>文件数</span>
          <strong>{{ files.length }}</strong>
          <small v-if="filesListHint" class="list-limit-hint">{{ filesListHint }}</small>
        </div>
        <div class="stat"><span>运行中</span><strong>{{ tasks.filter(t => t.status === 'running').length }}</strong></div>
      </section>

      <section class="grid">
        <div class="panel command">
          <div class="panel-title">
            <h2>链接解析</h2>
            <button @click="refresh">刷新</button>
          </div>
          <textarea v-model="links" placeholder="每行一个公开视频链接、m3u8 或媒体直链"></textarea>
          <div class="actions">
            <button class="primary" :disabled="busy || !links.trim()" @click="parseLinks">自动识别</button>
            <button :disabled="busy || resources.length === 0" @click="createBatch">加入下载队列</button>
          </div>
          <p v-if="message" class="error">{{ message }}</p>
        </div>

        <div class="panel">
          <div class="panel-title">
            <h2>规则状态</h2>
            <span>{{ ruleStatus || '未检查' }}</span>
          </div>
          <p>抖音解析器：{{ douyinResolverStatusText }}</p>
          <p>{{ douyinResolverUpdateText }}</p>
          <div class="actions">
            <button @click="checkRules">检查规则</button>
            <button :disabled="checkingResolverUpdate" @click="checkResolverUpdate">
              {{ checkingResolverUpdate ? '检查中' : '检查解析器更新' }}
            </button>
            <button v-if="isAdmin" @click="updateRules">更新规则</button>
            <button v-if="isAdmin" @click="createInvite">生成邀请码</button>
          </div>
          <p v-if="inviteCode" class="invite">邀请码：{{ inviteCode }}</p>
        </div>
      </section>

      <section class="panel xhs-external">
        <div class="panel-title">
          <h2><span class="plat-dot" style="background:#FF2442"></span>小红书 <span class="ext-badge">外部工具 ↗</span></h2>
        </div>
        <p>小红书采集与下载在独立工作台完成，文件不进本站文件库、不计配额，需单独注册并登录小红书账号。</p>
        <div class="actions">
          <button class="xhs-btn" @click="openXhs"><PlatformIcon name="xhs" /> 打开小红书工作台 ↗</button>
        </div>
      </section>

      <section class="panel">
        <div class="panel-title">
          <h2>解析结果</h2>
          <span>{{ resources.length }} 条</span>
        </div>
        <div class="table">
          <div class="row head resource-row"><span>平台</span><span>类型</span><span>标题</span><span>链接</span></div>
          <div v-for="item in resources" :key="item.url" class="row resource-row">
            <span>{{ item.platform }}</span>
            <span>{{ item.type }}</span>
            <span>{{ item.title || '-' }}</span>
            <span class="truncate">{{ item.url }}</span>
          </div>
        </div>
      </section>

      <section class="panel" data-testid="tasks-section">
        <div class="panel-title">
          <h2>下载任务</h2>
          <span>{{ tasks.length }} 条<span v-if="tasksListHint" class="list-limit-hint"> · {{ tasksListHint }}</span></span>
        </div>
        <div class="task-toolbar">
          <div class="task-channels" role="tablist" aria-label="任务渠道">
            <button
              v-for="channel in taskChannels"
              :key="channel.value"
              role="tab"
              :aria-selected="selectedTaskPlatform === channel.value"
              :class="{ active: selectedTaskPlatform === channel.value }"
              :style="{ '--plat': channel.color }"
              @click="selectedTaskPlatform = channel.value"
            >
              <PlatformIcon v-if="channel.icon" :name="channel.icon" />
              <span class="plat-dot" :style="{ background: channel.color }"></span>
              {{ channel.label }} <span>{{ channel.count }}</span>
            </button>
          </div>
          <button
            class="danger"
            data-testid="clear-tasks"
            :disabled="clearingTasks || currentClearableTaskCount === 0"
            @click="clearTasks"
          >
            {{ clearingTasks ? '清空中' : '清空当前渠道' }}
          </button>
        </div>
        <div class="table">
          <div class="row head task-row"><span>渠道</span><span>任务</span><span>状态</span><span>进度</span><span>错误</span><span>操作</span></div>
          <div v-for="task in visibleTasks" :key="task.id" class="row task-row">
            <span>{{ channelLabel(task.platform) }}</span>
            <span class="truncate">#{{ task.id }} {{ task.title }}</span>
            <span>{{ task.status }}</span>
            <span>{{ task.progress }}%</span>
            <span class="truncate">{{ task.error || '-' }}</span>
            <span><button v-if="['queued','running'].includes(task.status)" @click="cancelTask(task)">取消</button></span>
          </div>
        </div>
      </section>

      <section class="panel" data-testid="files-section">
        <div class="panel-title">
          <h2>文件库</h2>
          <span>{{ files.length }} 个文件<span v-if="filesListHint" class="list-limit-hint"> · {{ filesListHint }}</span></span>
        </div>
        <div class="quota-bar" v-if="quota.quotaBytes > 0">
          <div class="quota-fill" :class="usageClass" :style="{ width: usagePercent + '%' }"></div>
          <span class="quota-text">已用 {{ formatBytes(quota.usedBytes) }} / {{ formatBytes(quota.quotaBytes) }}</span>
        </div>
        <div class="file-toolbar" v-if="files.length > 0">
          <label class="check-label">
            <input type="checkbox" :checked="allPageSelected" @change="toggleAllPage" />
            全选当页
          </label>
          <button
            :disabled="!hasSelection || downloadingBatch || deletingFiles"
            @click="batchDownloadFiles"
          >
            {{ downloadingBatch ? '下载中' : `下载选中 (${selectedFileIds.size})` }}
          </button>
          <button
            class="danger-btn"
            :disabled="!hasSelection || deletingFiles"
            @click="batchDeleteFiles"
          >
            {{ deletingFiles ? '删除中' : `删除选中 (${selectedFileIds.size})` }}
          </button>
        </div>
        <div class="table">
          <div class="row head file-row file-row-with-check">
            <span class="check-col"></span>
            <span>文件</span><span>大小</span><span>过期时间</span><span>操作</span>
          </div>
          <div v-for="file in pagedFiles" :key="file.id" class="row file-row file-row-with-check">
            <span class="check-col">
              <input type="checkbox" :checked="selectedFileIds.has(file.id)" @change="toggleFileSelection(file.id)" />
            </span>
            <span>{{ file.fileName }}</span>
            <span>{{ formatBytes(file.sizeBytes) }}</span>
            <span>{{ new Date(file.expiresAt).toLocaleString() }}</span>
            <span class="inline-actions">
              <button data-testid="file-download" @click="downloadFile(file)">下载</button>
              <button data-testid="file-delete" @click="deleteFile(file)">删除</button>
            </span>
          </div>
        </div>
        <div class="pagination" v-if="fileTotalPages > 1">
          <button :disabled="filePage <= 1" @click="goToFilePage(1)">首页</button>
          <button :disabled="filePage <= 1" @click="goToFilePage(filePage - 1)">上一页</button>
          <span class="page-info">{{ filePage }} / {{ fileTotalPages }}</span>
          <button :disabled="filePage >= fileTotalPages" @click="goToFilePage(filePage + 1)">下一页</button>
          <button :disabled="filePage >= fileTotalPages" @click="goToFilePage(fileTotalPages)">末页</button>
        </div>
      </section>
    </template>
  </main>
</template>
