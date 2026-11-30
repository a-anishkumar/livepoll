import { Link } from 'react-router-dom'
import { Button } from '@/components/ui'
import { useAuth } from '@/context/AuthContext'

export function HomePage() {
  const { isAuthenticated } = useAuth()

  return (
    <div className="mx-auto max-w-4xl px-4 py-20 text-center">
      <div className="mb-6 text-6xl" aria-hidden="true">📊</div>
      <h1 className="mb-4 text-4xl sm:text-5xl font-extrabold tracking-tight text-gray-900 dark:text-gray-100">
        Live Polling,{' '}
        <span className="text-indigo-600 dark:text-indigo-400">Supercharged</span>
      </h1>
      <p className="mx-auto mb-10 max-w-xl text-lg text-gray-500 dark:text-gray-400">
        Create a poll, share the link, and watch results update in real time — no page refresh needed.
        Perfect for meetings, classrooms, events, and beyond.
      </p>
      <div className="flex flex-wrap justify-center gap-4">
        {isAuthenticated ? (
          <>
            <Link to="/create">
              <Button size="lg">Create a Poll</Button>
            </Link>
            <Link to="/dashboard">
              <Button size="lg" variant="secondary">My Polls</Button>
            </Link>
          </>
        ) : (
          <>
            <Link to="/signup"><Button size="lg">Get Started Free</Button></Link>
            <Link to="/login"><Button size="lg" variant="secondary">Sign in</Button></Link>
          </>
        )}
      </div>

      <div className="mt-20 grid gap-6 sm:grid-cols-3">
        {[
          { icon: '⚡', title: 'Real-time results', desc: 'Results update instantly over WebSocket — no polling, no refresh.' },
          { icon: '🔒', title: 'Duplicate-vote prevention', desc: 'Two-layer protection: Redis fast-path and MongoDB unique index.' },
          { icon: '📱', title: 'Mobile-first', desc: 'Fully responsive, dark-mode ready, and accessible out of the box.' },
        ].map((f) => (
          <div
            key={f.title}
            className="rounded-xl border border-gray-100 bg-white p-6 text-left shadow-sm dark:border-gray-800 dark:bg-gray-900"
          >
            <div className="mb-3 text-3xl" aria-hidden="true">{f.icon}</div>
            <h3 className="mb-1 font-semibold text-gray-900 dark:text-gray-100">{f.title}</h3>
            <p className="text-sm text-gray-500 dark:text-gray-400">{f.desc}</p>
          </div>
        ))}
      </div>
    </div>
  )
}

export function NotFoundPage() {
  return (
    <div className="flex min-h-[70vh] flex-col items-center justify-center gap-4 text-center px-4">
      <div className="text-6xl" aria-hidden="true">🗺️</div>
      <h1 className="text-4xl font-bold text-gray-900 dark:text-gray-100">404</h1>
      <p className="text-lg text-gray-500 dark:text-gray-400">This page doesn&apos;t exist.</p>
      <Link to="/">
        <Button>Go home</Button>
      </Link>
    </div>
  )
}
