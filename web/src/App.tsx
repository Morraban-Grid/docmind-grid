import AuthForm from './components/AuthForm'
import ChatPanel from './components/ChatPanel'
import DocumentPanel from './components/DocumentPanel'
import { AuthProvider, useAuth } from './auth/AuthContext'

function Shell() {
  const { user, loading, logout } = useAuth()

  if (loading) {
    return (
      <main className="flex min-h-screen items-center justify-center bg-slate-950 text-slate-400">
        Loading…
      </main>
    )
  }
  if (!user) return <AuthForm />

  return (
    <div className="flex h-screen flex-col bg-slate-950 text-slate-100">
      <header className="flex items-center justify-between border-b border-slate-800 px-4 py-3">
        <h1 className="font-bold">docmind-grid</h1>
        <div className="flex items-center gap-3 text-sm">
          <span className="text-slate-400">{user.email}</span>
          <button onClick={logout} className="rounded-md bg-slate-800 px-3 py-1 hover:bg-slate-700">
            Sign out
          </button>
        </div>
      </header>
      <main className="grid min-h-0 flex-1 gap-6 p-4 md:grid-cols-[22rem_1fr]">
        <div className="min-h-0 overflow-y-auto">
          <DocumentPanel />
        </div>
        <ChatPanel />
      </main>
    </div>
  )
}

export default function App() {
  return (
    <AuthProvider>
      <Shell />
    </AuthProvider>
  )
}
