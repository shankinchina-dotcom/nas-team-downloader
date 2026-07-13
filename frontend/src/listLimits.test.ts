import { describe, expect, it } from 'vitest'
import { LIST_DISPLAY_LIMIT, listLimitHint } from './listLimits'

describe('listLimitHint', () => {
  it('未达上限时返回空字符串', () => {
    expect(listLimitHint(0)).toBe('')
    expect(listLimitHint(199)).toBe('')
    expect(listLimitHint(199, 200)).toBe('')
  })

  it('达到默认 200 上限时返回中文提示', () => {
    expect(listLimitHint(200)).toBe('仅显示最近 200 条')
    expect(listLimitHint(250)).toBe('仅显示最近 200 条')
  })

  it('达到自定义上限时使用对应数量', () => {
    expect(listLimitHint(10, 10)).toBe('仅显示最近 10 条')
    expect(listLimitHint(9, 10)).toBe('')
  })

  it('导出的显示上限为 200', () => {
    expect(LIST_DISPLAY_LIMIT).toBe(200)
  })
})
