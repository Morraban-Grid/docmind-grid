import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../auth/AuthContext'
import * as client from '../api/client'
import AuthForm from './AuthForm'
import ChatPanel from './ChatPanel'
import DocumentPanel from './DocumentPanel'
import { validateFile } from '../lib/validateFile'
import type { DocumentItem } from '../api/types'

const doc = (over: Partial<DocumentItem> = {}): DocumentItem => ({
  id: '1',
  filename: 'policy.pdf',
  content_type: 'application/pdf',
  size_bytes: 2048,
  status: 'ready',
  created_at: '2026-01-01T00:00:00Z',
  ...over,
})

beforeEach(() => sessionStorage.clear())
afterEach(() => vi.restoreAllMocks())

describe('validateFile', () => {
  it('accepts PDF/DOCX and rejects other types, empty and oversized files', () => {
    expect(validateFile(new File(['x'], 'a.PDF'))).toBeNull()
    expect(validateFile(new File(['x'], 'a.docx'))).toBeNull()
    expect(validateFile(new File(['x'], 'a.exe'))).toMatch(/PDF and DOCX/)
    expect(validateFile(new File([], 'a.pdf'))).toMatch(/empty/)
    expect(validateFile(new File([new Uint8Array(10 * 1024 * 1024 + 1)], 'a.pdf'))).toMatch(/10 MB/)
  })
})

describe('AuthForm', () => {
  it('logs in and shows server errors', async () => {
    vi.spyOn(client.api, 'login').mockRejectedValue(new client.ApiError(401, 'invalid credentials'))
    render(
      <AuthProvider>
        <AuthForm />
      </AuthProvider>,
    )
    const user = userEvent.setup()
    await user.type(screen.getByLabelText('Email'), 'a@b.co')
    await user.type(screen.getByLabelText('Password'), 'correct-horse')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('invalid credentials')
    expect(client.api.login).toHaveBeenCalledWith('a@b.co', 'correct-horse')
  })

  it('switches to registration', async () => {
    render(
      <AuthProvider>
        <AuthForm />
      </AuthProvider>,
    )
    await userEvent.click(screen.getByRole('button', { name: /Need an account/ }))
    expect(screen.getByRole('button', { name: 'Create account' })).toBeInTheDocument()
  })
})

describe('DocumentPanel', () => {
  it('lists documents with their status and note', async () => {
    vi.spyOn(client.api, 'listDocuments').mockResolvedValue([
      doc(),
      doc({ id: '2', filename: 'scan.pdf', status: 'failed', status_note: 'no extractable text' }),
    ])
    render(<DocumentPanel />)
    expect(await screen.findByText('policy.pdf')).toBeInTheDocument()
    expect(screen.getByText('ready')).toBeInTheDocument()
    expect(screen.getByText('no extractable text')).toBeInTheDocument()
  })

  it('refuses unsupported files without calling the API', async () => {
    vi.spyOn(client.api, 'listDocuments').mockResolvedValue([])
    const upload = vi.spyOn(client.api, 'uploadDocument')
    render(<DocumentPanel />)
    const input = screen.getByLabelText('Upload document') as HTMLInputElement
    // userEvent honours the accept attribute, so fire the change directly.
    const { fireEvent } = await import('@testing-library/react')
    fireEvent.change(input, { target: { files: [new File(['x'], 'malware.exe')] } })
    expect(await screen.findByRole('alert')).toHaveTextContent('Only PDF and DOCX')
    expect(upload).not.toHaveBeenCalled()
  })

  it('uploads a valid file and refreshes', async () => {
    const list = vi.spyOn(client.api, 'listDocuments').mockResolvedValue([])
    const upload = vi.spyOn(client.api, 'uploadDocument').mockResolvedValue(doc())
    render(<DocumentPanel />)
    await userEvent.upload(screen.getByLabelText('Upload document'), new File(['%PDF-'], 'a.pdf'))
    await waitFor(() => expect(upload).toHaveBeenCalledOnce())
    await waitFor(() => expect(list).toHaveBeenCalledTimes(2))
  })

  it('asks for confirmation before deleting', async () => {
    vi.spyOn(client.api, 'listDocuments').mockResolvedValue([doc()])
    const del = vi.spyOn(client.api, 'deleteDocument').mockResolvedValue()
    const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true)
    render(<DocumentPanel />)
    const button = await screen.findByRole('button', { name: 'Delete' })
    await userEvent.click(button)
    expect(del).not.toHaveBeenCalled()
    await userEvent.click(button)
    await waitFor(() => expect(del).toHaveBeenCalledWith('1'))
    expect(confirm).toHaveBeenCalledTimes(2)
  })

  it('polls while a document is processing', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    const list = vi
      .spyOn(client.api, 'listDocuments')
      .mockResolvedValueOnce([doc({ status: 'processing' })])
      .mockResolvedValue([doc({ status: 'ready' })])
    render(<DocumentPanel />)
    expect(await screen.findByText('processing')).toBeInTheDocument()
    await vi.advanceTimersByTimeAsync(2100)
    expect(await screen.findByText('ready')).toBeInTheDocument()
    const calls = list.mock.calls.length
    await vi.advanceTimersByTimeAsync(6000)
    expect(list.mock.calls.length).toBe(calls) // stops polling once nothing is processing
    vi.useRealTimers()
  })
})

describe('ChatPanel', () => {
  it('streams an answer and shows numbered sources', async () => {
    vi.spyOn(client, 'streamQuery').mockImplementation(async (_q, handlers) => {
      handlers.onSources([{ document_id: 'd', filename: 'policy.pdf', page: 2, snippet: 'twenty five days' }])
      handlers.onToken('Twenty five ')
      handlers.onToken('days [1].')
    })
    render(<ChatPanel />)
    await userEvent.type(screen.getByLabelText('Question'), 'How many days?')
    await userEvent.click(screen.getByRole('button', { name: 'Ask' }))
    expect(await screen.findByText(/Twenty five days \[1\]\./)).toBeInTheDocument()
    expect(screen.getByText('[1] policy.pdf, page 2')).toBeInTheDocument()
    expect(screen.getByLabelText('Your question')).toHaveTextContent('How many days?')
  })

  it('renders model output as plain text, never as HTML', async () => {
    vi.spyOn(client, 'streamQuery').mockImplementation(async (_q, handlers) => {
      handlers.onToken('<img src=x onerror=alert(1)> <b>bold</b>')
    })
    const { container } = render(<ChatPanel />)
    await userEvent.type(screen.getByLabelText('Question'), 'hi')
    await userEvent.click(screen.getByRole('button', { name: 'Ask' }))
    await screen.findByText(/<b>bold<\/b>/)
    expect(container.querySelector('img, b')).toBeNull()
  })

  it('shows an error when the query fails', async () => {
    vi.spyOn(client, 'streamQuery').mockRejectedValue(new client.ApiError(502, 'document index service unavailable'))
    render(<ChatPanel />)
    await userEvent.type(screen.getByLabelText('Question'), 'hi')
    await userEvent.click(screen.getByRole('button', { name: 'Ask' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('document index service unavailable')
  })

  it('shows a progress hint until the first token arrives', async () => {
    let send: (t: string) => void = () => {}
    let finish: () => void = () => {}
    vi.spyOn(client, 'streamQuery').mockImplementation(
      (_q, handlers) =>
        new Promise<void>((resolve) => {
          send = handlers.onToken
          finish = resolve
        }),
    )
    render(<ChatPanel />)
    await userEvent.type(screen.getByLabelText('Question'), 'hi')
    await userEvent.click(screen.getByRole('button', { name: 'Ask' }))
    expect(screen.getByText(/Generating the answer/)).toBeInTheDocument()
    act(() => send('Hello'))
    expect(screen.queryByText(/Generating the answer/)).not.toBeInTheDocument()
    await act(async () => finish())
  })

  it('does not submit blank questions', () => {
    render(<ChatPanel />)
    expect(screen.getByRole('button', { name: 'Ask' })).toBeDisabled()
  })
})
