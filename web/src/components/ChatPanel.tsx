import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { streamQuery } from '../api/client'
import type { Source } from '../api/types'

interface Message {
  id: number
  role: 'user' | 'assistant'
  text: string
  sources: Source[]
  error?: string
  streaming?: boolean
}

const MAX_QUESTION = 2000

export default function ChatPanel() {
  const [messages, setMessages] = useState<Message[]>([])
  const [question, setQuestion] = useState('')
  const [busy, setBusy] = useState(false)
  const abort = useRef<AbortController | null>(null)
  const nextId = useRef(1)
  const log = useRef<HTMLDivElement>(null)

  useEffect(() => {
    // Scroll only the message list; scrollIntoView would also move the whole page.
    if (log.current) log.current.scrollTop = log.current.scrollHeight
  }, [messages])

  useEffect(() => () => abort.current?.abort(), [])

  function update(id: number, change: (m: Message) => Message) {
    setMessages((all) => all.map((m) => (m.id === id ? change(m) : m)))
  }

  async function ask(e: FormEvent) {
    e.preventDefault()
    const text = question.trim()
    if (!text || busy) return

    const assistantId = nextId.current + 1
    setMessages((all) => [
      ...all,
      { id: nextId.current, role: 'user', text, sources: [] },
      { id: assistantId, role: 'assistant', text: '', sources: [], streaming: true },
    ])
    nextId.current += 2
    setQuestion('')
    setBusy(true)

    const controller = new AbortController()
    abort.current = controller
    try {
      await streamQuery(
        text,
        {
          onSources: (sources) => update(assistantId, (m) => ({ ...m, sources })),
          onToken: (t) => update(assistantId, (m) => ({ ...m, text: m.text + t })),
        },
        controller.signal,
      )
      update(assistantId, (m) => ({ ...m, streaming: false }))
    } catch (err) {
      const stopped = controller.signal.aborted
      update(assistantId, (m) => ({
        ...m,
        streaming: false,
        error: stopped ? undefined : err instanceof Error ? err.message : 'Query failed',
        text: stopped && !m.text ? '(stopped)' : m.text,
      }))
    } finally {
      setBusy(false)
      abort.current = null
    }
  }

  return (
    <section aria-label="Chat" className="flex h-full min-h-0 min-w-0 flex-col">
      <div
        ref={log}
        className="min-h-0 flex-1 space-y-4 overflow-x-hidden overflow-y-auto pr-1 [overflow-wrap:anywhere]"
        aria-live="polite"
      >
        {messages.length === 0 && (
          <p className="text-sm text-slate-500">
            Ask a question about your documents. Answers cite their sources as [1], [2]…
          </p>
        )}
        {messages.map((m) => (
          <article
            key={m.id}
            aria-label={m.role === 'user' ? 'Your question' : 'Answer'}
            className={m.role === 'user' ? 'ml-auto max-w-[85%] rounded-lg bg-sky-900 p-3' : 'max-w-[95%]'}
          >
            {/* Plain text only: model output is never injected as HTML. */}
            <p className="whitespace-pre-wrap">
              {m.text}
              {m.streaming && <span className="animate-pulse">▍</span>}
            </p>
            {m.streaming && !m.text && (
              <p className="text-sm text-slate-500">Generating the answer… this can take a while without a GPU.</p>
            )}
            {m.error && (
              <p role="alert" className="mt-2 rounded-md bg-red-950 px-3 py-2 text-sm text-red-300">
                {m.error}
              </p>
            )}
            {m.sources.length > 0 && (
              <ol className="mt-3 space-y-1 border-t border-slate-800 pt-2 text-xs text-slate-400">
                {m.sources.map((s, i) => (
                  <li key={`${s.document_id}-${s.page}-${i}`}>
                    <span className="font-medium text-slate-300">
                      [{i + 1}] {s.filename || 'Unknown document'}, page {s.page}
                    </span>
                    <span className="block truncate">{s.snippet}</span>
                  </li>
                ))}
              </ol>
            )}
          </article>
        ))}
      </div>

      <form onSubmit={ask} className="mt-3 flex gap-2">
        <input
          value={question}
          onChange={(e) => setQuestion(e.target.value)}
          maxLength={MAX_QUESTION}
          placeholder="Ask about your documents…"
          aria-label="Question"
          disabled={busy}
          className="min-w-0 flex-1 rounded-md border border-slate-700 bg-slate-800 px-3 py-2 outline-none focus:border-sky-500 disabled:opacity-60"
        />
        {busy ? (
          <button
            type="button"
            onClick={() => abort.current?.abort()}
            className="rounded-md bg-slate-700 px-4 py-2 font-medium hover:bg-slate-600"
          >
            Stop
          </button>
        ) : (
          <button
            type="submit"
            disabled={!question.trim()}
            className="rounded-md bg-sky-600 px-4 py-2 font-medium hover:bg-sky-500 disabled:opacity-50"
          >
            Ask
          </button>
        )}
      </form>
    </section>
  )
}
