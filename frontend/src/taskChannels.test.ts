import { describe, expect, it } from 'vitest'
import { clearableTaskCount, filterTasksByPlatform, taskChannelOptions } from './taskChannels'

const tasks = [
  { id: 1, platform: 'direct', status: 'error' },
  { id: 2, platform: 'bilibili', status: 'done' },
  { id: 3, platform: 'bilibili', status: 'running' },
  { id: 4, platform: 'wechat', status: 'canceled' }
]

describe('task channel helpers', () => {
  it('按固定顺序生成带数量的渠道标签', () => {
    expect(taskChannelOptions(tasks)).toEqual([
      { value: 'all', label: '全部', count: 4 },
      { value: 'bilibili', label: 'B站', count: 2 },
      { value: 'wechat', label: '视频号', count: 1 },
      { value: 'direct', label: '直链', count: 1 }
    ])
  })

  it('按当前渠道筛选任务', () => {
    expect(filterTasksByPlatform(tasks, 'bilibili').map(task => task.id)).toEqual([2, 3])
    expect(filterTasksByPlatform(tasks, 'all')).toHaveLength(4)
  })

  it('只统计当前渠道的终态任务', () => {
    expect(clearableTaskCount(tasks, 'bilibili')).toBe(1)
    expect(clearableTaskCount(tasks, 'all')).toBe(3)
  })
})
