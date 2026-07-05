import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from './api'

describe('api', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('reports a non-JSON proxy error by HTTP status', async () => {
	vi.stubGlobal('localStorage', {
		getItem: vi.fn().mockReturnValue(''),
		setItem: vi.fn(),
		removeItem: vi.fn()
	})
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(
      '<html><h1>504 Gateway Time-out</h1></html>',
      { status: 504, headers: { 'Content-Type': 'text/html' } }
    )))

    await expect(api('/api/links/parse')).rejects.toThrow('HTTP 504')
  })
})
