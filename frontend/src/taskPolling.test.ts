import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createTaskPoller } from './taskPolling'

describe('createTaskPoller', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('每秒刷新活动任务并在任务结束后停止', async () => {
    const refresh = vi.fn()
      .mockResolvedValueOnce(true)
      .mockResolvedValueOnce(false)
    const poller = createTaskPoller(refresh)

    poller.update(true)
    await vi.advanceTimersByTimeAsync(1000)
    expect(refresh).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(1000)
    expect(refresh).toHaveBeenCalledTimes(2)
    expect(vi.getTimerCount()).toBe(0)
  })

  it('刷新失败后三秒重试', async () => {
    const refresh = vi.fn()
      .mockRejectedValueOnce(new Error('network'))
      .mockResolvedValueOnce(false)
    const poller = createTaskPoller(refresh)

    poller.update(true)
    await vi.advanceTimersByTimeAsync(1000)
    expect(refresh).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(2999)
    expect(refresh).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(refresh).toHaveBeenCalledTimes(2)
  })

  it('进行中的刷新不会重叠', async () => {
    let resolveRefresh: ((active: boolean) => void) | undefined
    const refresh = vi.fn(() => new Promise<boolean>((resolve) => {
      resolveRefresh = resolve
    }))
    const poller = createTaskPoller(refresh)

    poller.update(true)
    await vi.advanceTimersByTimeAsync(1000)
    poller.update(true)
    await vi.advanceTimersByTimeAsync(5000)
    expect(refresh).toHaveBeenCalledTimes(1)

    resolveRefresh?.(false)
    await Promise.resolve()
  })

  it('停止后清除待执行刷新', async () => {
    const refresh = vi.fn().mockResolvedValue(true)
    const poller = createTaskPoller(refresh)

    poller.update(true)
    poller.stop()
    await vi.advanceTimersByTimeAsync(1000)

    expect(refresh).not.toHaveBeenCalled()
    expect(vi.getTimerCount()).toBe(0)
  })
})
