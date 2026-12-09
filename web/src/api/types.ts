export type DocumentStatus = 'processing' | 'ready' | 'failed'

export interface DocumentItem {
  id: string
  filename: string
  content_type: string
  size_bytes: number
  status: DocumentStatus
  status_note?: string
  created_at: string
}

export interface User {
  id: string
  email: string
}

export interface Source {
  document_id: string
  filename: string
  page: number
  snippet: string
}
