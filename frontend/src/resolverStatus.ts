export interface ResolverStatus {
  configured: boolean
  healthy: boolean
  revision: string
}

export interface ResolverUpdate {
  configured: boolean
  healthy: boolean
  revision: string
  latestRevision: string
  updateAvailable: boolean
  checkError: string
}

export function formatResolverStatus(status: ResolverStatus) {
  if (!status.configured) return '抖音解析器未配置'
  if (!status.healthy) return withRevision('抖音解析器异常', status.revision)
  return withRevision('抖音解析器正常', status.revision)
}

export function formatResolverUpdate(update: ResolverUpdate) {
  if (update.checkError) return `检查失败：${update.checkError}`
  if (!update.configured) return '抖音解析器未配置'
  if (!update.healthy) return withRevision('抖音解析器异常', update.revision)
  if (update.updateAvailable) return `发现抖音解析器上游更新 ${shortRevision(update.latestRevision)}`
  const revision = shortRevision(update.revision || update.latestRevision)
  return revision ? `抖音解析器已是最新 ${revision}` : '抖音解析器已是最新'
}

export function formatResolverUpdateError(error: unknown) {
  const message = error instanceof Error ? error.message : String(error)
  return `检查失败：${message}`
}

export async function loadResolverStatusBestEffort(load: () => Promise<ResolverStatus>) {
  try {
    return await load()
  } catch {
    return null
  }
}

export function startResolverStatusLoad(
  load: () => Promise<ResolverStatus>,
  apply: (status: ResolverStatus) => void
) {
  void loadResolverStatusBestEffort(load).then(status => {
    if (status) apply(status)
  })
}

function withRevision(label: string, revision: string) {
  const short = shortRevision(revision)
  return short ? `${label} · ${short}` : label
}

function shortRevision(revision: string) {
  return revision.trim().slice(0, 7)
}
