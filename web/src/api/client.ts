import { createSSEParser } from './sse'
import type { DocumentItem, Source, User } from './types'

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

let token: string | null = null
let onUnauthorized: () => void = () => {}

/** Configure the token used for requests and the callback run when the server rejects it. */
export function configureApi(options: { token: string | null; onUnauthorized: () => void }) {
  token = options.token
  onUnauthorized = options.onUnauthorized
}

async function errorFrom(response: Response): Promise<ApiError> {
  let message = `Request failed (${response.status})`
  try {
    const body = await response.json()
    if (typeof body?.error === 'string') message = body.error
  } catch {
    // keep the generic message
  }
  return new ApiError(response.status, message)
}

async function request(path: string, init: RequestInit = {}): Promise<Response> {
  const headers = new Headers(init.headers)
  if (token) headers.set('Authorization', `Bearer ${token}`)
  const response = await fetch(`/api${path}`, { ...init, headers })
  if (response.status === 401 && token) onUnauthorized()
  if (!response.ok) throw await errorFrom(response)
  return response
}

function json(body: unknown): RequestInit {
  return {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  }
}

export const api = {
  async register(email: string, password: string): Promise<User> {
    return (await request('/auth/register', json({ email, password }))).json()
  },

  async login(email: string, password: string): Promise<string> {
    const body = await (await request('/auth/login', json({ email, password }))).json()
    return body.access_token as string
  },

  async me(): Promise<User> {
    return (await request('/me')).json()
  },

  async listDocuments(): Promise<DocumentItem[]> {
    return (await request('/documents')).json()
  },

  async uploadDocument(file: File): Promise<DocumentItem> {
    const form = new FormData()
    form.append('file', file)
    return (await request('/documents', { method: 'POST', body: form })).json()
  },

  async deleteDocument(id: string): Promise<void> {
    await request(`/documents/${id}`, { method: 'DELETE' })
  },

  async reindexDocument(id: string): Promise<void> {
    await request(`/documents/${id}/reindex`, { method: 'POST' })
  },
}

export interface QueryHandlers {
  onSources: (sources: Source[]) => void
  onToken: (text: string) => void
}

/** Streams an answer. Resolves when the server sends "done"; rejects on any error. */
export async function streamQuery(
  question: string,
  handlers: QueryHandlers,
  signal?: AbortSignal,
): Promise<void> {
  const response = await request('/query', { ...json({ question }), signal })
  if (!response.body) throw new ApiError(500, 'Streaming is not supported by this browser')

  const parse = createSSEParser()
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader()
  for (;;) {
    const { done, value } = await reader.read()
    if (done) throw new ApiError(502, 'The answer was interrupted')
    for (const event of parse(value)) {
      const payload = JSON.parse(event.data)
      if (event.event === 'sources') handlers.onSources(payload as Source[])
      else if (event.event === 'token') handlers.onToken(payload.text as string)
      else if (event.event === 'error') throw new ApiError(502, payload.error ?? 'Query failed')
      else if (event.event === 'done') return
    }
  }
}
