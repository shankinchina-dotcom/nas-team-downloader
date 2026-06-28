interface ChannelTask {
  platform: string
  status: string
}

const channelOrder = ['bilibili', 'wechat', 'douyin', 'xhs', 'direct']
const channelLabels: Record<string, string> = {
  bilibili: 'B站',
  wechat: '视频号',
  douyin: '抖音',
  xhs: '小红书',
  direct: '直链'
}
const terminalStatuses = new Set(['done', 'error', 'canceled'])

export function channelLabel(platform: string) {
  return channelLabels[platform] || platform
}

export function taskChannelOptions(tasks: ChannelTask[]) {
  const counts = new Map<string, number>()
  for (const task of tasks) {
    counts.set(task.platform, (counts.get(task.platform) || 0) + 1)
  }
  const platforms = [...counts.keys()].sort((left, right) => {
    const leftIndex = channelOrder.indexOf(left)
    const rightIndex = channelOrder.indexOf(right)
    if (leftIndex === -1 && rightIndex === -1) return left.localeCompare(right)
    if (leftIndex === -1) return 1
    if (rightIndex === -1) return -1
    return leftIndex - rightIndex
  })
  return [
    { value: 'all', label: '全部', count: tasks.length },
    ...platforms.map(value => ({ value, label: channelLabel(value), count: counts.get(value) || 0 }))
  ]
}

export function filterTasksByPlatform<T extends ChannelTask>(tasks: T[], platform: string) {
  return platform === 'all' ? tasks : tasks.filter(task => task.platform === platform)
}

export function clearableTaskCount(tasks: ChannelTask[], platform: string) {
  return filterTasksByPlatform(tasks, platform).filter(task => terminalStatuses.has(task.status)).length
}
