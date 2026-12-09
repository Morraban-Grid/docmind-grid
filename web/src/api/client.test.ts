import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, api, configureApi, streamQuery } from './client'

function sseResponse(chunks: string[], status = 200): Response {
  const enc = new TextEncoder()
  const body = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const c of chunks) controller.enqueue(enc.encode(c))
      controller.close()
    },
  })
  return new Response(body, { status, headers: { 'Content-Type': 'text/event-stream' } })
}

const fetchMock = vi.fn()

beforeEach(() => {
  vi.stubGlobal('fetch', fetchMock)
  configureApi({ token: 'tok', onUnauthorized: () => {} })
})
afterEach(() => {
  fetchMock.mockReset()
  vi.unstubAllGlobals()
})

describe('request handling', () => {
  it('sends the bearer token and surfaces server error messages', async () => {
    fetchMock.mockResolvedValue(Response.json({ error: 'email already registered' }, { status: 409 }))
    await expect(api.register('a@b.co', 'password1')).rejects.toMatchObject({
      status: 409,
      message: 'email already registered',
    })
    const headers = fetchMock.mock.calls[0][1].headers as Headers
    expect(headers.get('Authorization')).toBe('Bearer tok')
  })

  it('calls onUnauthorized when the server rejects the token', async () => {
    const onUnauthorized = vi.fn()
    configureApi({ token: 'expired', onUnauthorized })
    fetchMock.mockResolvedValue(Response.json({ error: 'invalid token' }, { status: 401 }))
    await expect(api.me()).rejects.toBeInstanceOf(ApiError)
    expect(onUnauthorized).toHaveBeenCalledOnce()
  })

  it('does not call onUnauthorized for a failed login (no token yet)', async () => {
    const onUnauthorized = vi.fn()
    configureApi({ token: null, onUnauthorized })
    fetchMock.mockResolvedValue(Response.json({ error: 'invalid credentials' }, { status: 401 }))
    await expect(api.login('a@b.co', 'x')).rejects.toThrow('invalid credentials')
    expect(onUnauthorized).not.toHaveBeenCalled()
  })
})

describe('streamQuery', () => {
  it('delivers sources then tokens and resolves on done', async () => {
    fetchMock.mockResolvedValue(
      sseResponse([
        'event: sources\ndata: [{"document_id":"d","filename":"a.pdf","page":2,"snippet":"s"}]\n\n',
        'event: token\ndata: {"text":"Twenty "}\n\nevent: tok',
        'en\ndata: {"text":"five"}\n\nevent: done\ndata: {}\n\n',
      ]),
    )
    const sources: unknown[] = []
    let text = ''
    await streamQuery('q', { onSources: (s) => sources.push(...s), onToken: (t) => (text += t) })
    expect(text).toBe('Twenty five')
    expect(sources).toEqual([{ document_id: 'd', filename: 'a.pdf', page: 2, snippet: 's' }])
  })

  it('rejects on an SSE error event', async () => {
    fetchMock.mockResolvedValue(sseResponse(['event: error\ndata: {"error":"the answer was interrupted"}\n\n']))
    await expect(streamQuery('q', { onSources: () => {}, onToken: () => {} })).rejects.toThrow(
      'the answer was interrupted',
    )
  })

  it('rejects when the stream ends without done', async () => {
    fetchMock.mockResolvedValue(sseResponse(['event: token\ndata: {"text":"x"}\n\n']))
    await expect(streamQuery('q', { onSources: () => {}, onToken: () => {} })).rejects.toThrow('interrupted')
  })

  it('rejects with the HTTP error before streaming starts', async () => {
    fetchMock.mockResolvedValue(Response.json({ error: 'document index service unavailable' }, { status: 502 }))
    await expect(streamQuery('q', { onSources: () => {}, onToken: () => {} })).rejects.toMatchObject({
      status: 502,
    })
  })
})
