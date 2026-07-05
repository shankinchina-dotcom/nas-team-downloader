import { describe, expect, it } from 'vitest'
import {
  formatResolverStatus,
  formatResolverUpdate,
  formatResolverUpdateError,
  loadResolverStatusBestEffort,
  startResolverStatusLoad
} from './resolverStatus'

describe('resolver status helpers', () => {
  it('格式化解析器当前状态', () => {
    expect(formatResolverStatus({ configured: true, healthy: true, revision: 'b73c22a' })).toBe('抖音解析器正常 · b73c22a')
    expect(formatResolverStatus({ configured: false, healthy: false, revision: '' })).toBe('抖音解析器未配置')
    expect(formatResolverStatus({ configured: true, healthy: false, revision: 'b73c22a' })).toBe('抖音解析器异常 · b73c22a')
  })

  it('格式化解析器更新检查结果', () => {
    expect(formatResolverUpdate({
      configured: true,
      healthy: true,
      revision: 'b73c22a',
      latestRevision: 'abc1234',
      updateAvailable: true,
      checkError: ''
    })).toBe('发现抖音解析器上游更新 abc1234')

    expect(formatResolverUpdate({
      configured: true,
      healthy: true,
      revision: 'b73c22a',
      latestRevision: 'b73c22a',
      updateAvailable: false,
      checkError: ''
    })).toBe('抖音解析器已是最新 b73c22a')

    expect(formatResolverUpdate({
      configured: false,
      healthy: false,
      revision: '',
      latestRevision: '',
      updateAvailable: false,
      checkError: ''
    })).toBe('抖音解析器未配置')

    expect(formatResolverUpdate({
      configured: true,
      healthy: false,
      revision: 'b73c22a',
      latestRevision: '',
      updateAvailable: false,
      checkError: 'resolver_unavailable'
    })).toBe('检查失败：resolver_unavailable')

    expect(formatResolverUpdate({
      configured: true,
      healthy: true,
      revision: '',
      latestRevision: '',
      updateAvailable: false,
      checkError: ''
    })).toBe('抖音解析器已是最新')

    expect(formatResolverUpdateError(new Error('network unavailable')))
      .toBe('检查失败：network unavailable')
  })

  it('解析器状态加载失败时返回空值而不抛错', async () => {
    await expect(loadResolverStatusBestEffort(async () => {
      throw new Error('resolver status unavailable')
    })).resolves.toBeNull()
  })

  it('解析器状态在后台加载，不阻塞主流程', async () => {
    let resolveLoad: (status: {
      configured: boolean
      healthy: boolean
      revision: string
    }) => void = () => undefined
    const pending = new Promise<{
      configured: boolean
      healthy: boolean
      revision: string
    }>(resolve => {
      resolveLoad = resolve
    })
    let applied = ''

    expect(startResolverStatusLoad(() => pending, status => {
      applied = status.revision
    })).toBeUndefined()
    expect(applied).toBe('')

    resolveLoad({ configured: true, healthy: true, revision: 'b73c22a' })
    await pending
    await Promise.resolve()

    expect(applied).toBe('b73c22a')
  })
})
