import { useCallback, useEffect, useRef, useState } from 'react'
import type { ChangeEvent } from 'react'
import { api } from '../api/client'
import type { DocumentItem } from '../api/types'
import { validateFile } from '../lib/validateFile'

const POLL_MS = 2000

const STATUS_STYLE: Record<DocumentItem['status'], string> = {
  processing: 'bg-amber-900 text-amber-200',
  ready: 'bg-emerald-900 text-emerald-200',
  failed: 'bg-red-900 text-red-200',
}

function formatSize(bytes: number): string {
  return bytes < 1024 * 1024 ? `${Math.max(1, Math.round(bytes / 1024))} KB` : `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

export default function DocumentPanel() {
  const [docs, setDocs] = useState<DocumentItem[]>([])
  const [error, setError] = useState<string | null>(null)
  const [uploading, setUploading] = useState(false)
  const input = useRef<HTMLInputElement>(null)

  const refresh = useCallback(async () => {
    try {
      setDocs(await api.listDocuments())
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load documents')
    }
  }, [])

  useEffect(() => {
    let cancelled = false
    api
      .listDocuments()
      .then((list) => !cancelled && setDocs(list))
      .catch((err) => !cancelled && setError(err instanceof Error ? err.message : 'Could not load documents'))
    return () => {
      cancelled = true
    }
  }, [])

  // Poll only while something is being indexed.
  const hasProcessing = docs.some((d) => d.status === 'processing')
  useEffect(() => {
    if (!hasProcessing) return
    const id = setInterval(() => void refresh(), POLL_MS)
    return () => clearInterval(id)
  }, [hasProcessing, refresh])

  async function onFile(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0]
    e.target.value = ''
    if (!file) return
    const problem = validateFile(file)
    if (problem) return setError(problem)
    setError(null)
    setUploading(true)
    try {
      await api.uploadDocument(file)
      await refresh()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Upload failed')
    } finally {
      setUploading(false)
    }
  }

  async function act(action: () => Promise<void>) {
    setError(null)
    try {
      await action()
      await refresh()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Action failed')
    }
  }

  function remove(doc: DocumentItem) {
    if (window.confirm(`Delete "${doc.filename}"? This also removes its indexed content.`)) {
      void act(() => api.deleteDocument(doc.id))
    }
  }

  return (
    <section aria-label="Documents" className="flex flex-col gap-3">
      <div className="flex items-center justify-between">
        <h2 className="text-lg font-semibold">Documents</h2>
        <button
          onClick={() => input.current?.click()}
          disabled={uploading}
          className="rounded-md bg-sky-600 px-3 py-1.5 text-sm font-medium hover:bg-sky-500 disabled:opacity-50"
        >
          {uploading ? 'Uploading…' : 'Upload'}
        </button>
        <input
          ref={input}
          type="file"
          accept=".pdf,.docx"
          aria-label="Upload document"
          className="hidden"
          onChange={onFile}
        />
      </div>

      {error && (
        <p role="alert" className="rounded-md bg-red-950 px-3 py-2 text-sm text-red-300">
          {error}
        </p>
      )}

      {docs.length === 0 ? (
        <p className="text-sm text-slate-500">No documents yet. Upload a PDF or DOCX to get started.</p>
      ) : (
        <ul className="space-y-2">
          {docs.map((doc) => (
            <li key={doc.id} className="rounded-md bg-slate-900 p-3">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <p className="truncate font-medium" title={doc.filename}>
                    {doc.filename}
                  </p>
                  <p className="text-xs text-slate-500">{formatSize(doc.size_bytes)}</p>
                </div>
                <span className={`shrink-0 rounded px-2 py-0.5 text-xs ${STATUS_STYLE[doc.status]}`}>
                  {doc.status}
                </span>
              </div>
              {doc.status_note && <p className="mt-1 text-xs text-slate-400">{doc.status_note}</p>}
              <div className="mt-2 flex gap-3 text-xs">
                {doc.status !== 'processing' && (
                  <button
                    onClick={() => void act(() => api.reindexDocument(doc.id))}
                    className="text-sky-400 hover:underline"
                  >
                    Reindex
                  </button>
                )}
                <button onClick={() => remove(doc)} className="text-red-400 hover:underline">
                  Delete
                </button>
              </div>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
