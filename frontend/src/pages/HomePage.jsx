import { Link } from 'react-router-dom'
import { ArrowRight, BarChart3, Compass, ShieldCheck, Smartphone, Zap } from 'lucide-react'
import { Button } from '@/components/ui'
import { useAuth } from '@/context/AuthContext'

export function HomePage() {
  const { isAuthenticated } = useAuth()

  const features = [
    {
      icon: Zap,
      title: 'Real-time updates',
      desc: 'Results stream instantly over WebSockets backed by Redis Pub/Sub with zero page refresh.',
    },
    {
      icon: ShieldCheck,
      title: 'Duplicate-vote protection',
      desc: 'Two-layer enforcement using a Redis SET NX fast-path and a MongoDB unique compound index.',
    },
    {
      icon: Smartphone,
      title: 'Responsive and accessible',
      desc: 'Clean, mobile-first interface with QR sharing, keyboard navigation, and dark mode support.',
    },
  ]

  return (
    <div className="mx-auto max-w-5xl px-4 py-16 sm:px-6 sm:py-24">
      <div className="mx-auto max-w-2xl text-center">
        <div className="mb-6 inline-flex items-center gap-2 rounded-full border border-indigo-200 bg-indigo-50 px-3.5 py-1 text-xs font-medium text-indigo-700 dark:border-indigo-900/60 dark:bg-indigo-950/60 dark:text-indigo-300">
          <BarChart3 className="h-3.5 w-3.5" aria-hidden="true" />
          <span>Real-time Audience Polling</span>
        </div>

        <h1 className="mb-5 text-4xl font-extrabold tracking-tight text-gray-900 dark:text-gray-100 sm:text-5xl">
          Live Polling,{' '}
          <span className="text-indigo-600 dark:text-indigo-400">Built for Speed</span>
        </h1>

        <p className="mx-auto mb-9 max-w-xl text-base text-gray-600 dark:text-gray-400 sm:text-lg">
          Create a poll in seconds, share a link or QR code, and watch results update live for every
          participant without refreshing.
        </p>

        <div className="flex flex-wrap items-center justify-center gap-3">
          {isAuthenticated ? (
            <>
              <Link to="/create">
                <Button size="lg" className="gap-2">
                  <span>Create a Poll</span>
                  <ArrowRight className="h-4 w-4" aria-hidden="true" />
                </Button>
              </Link>
              <Link to="/dashboard">
                <Button size="lg" variant="secondary">My Polls</Button>
              </Link>
            </>
          ) : (
            <>
              <Link to="/signup">
                <Button size="lg" className="gap-2">
                  <span>Get Started</span>
                  <ArrowRight className="h-4 w-4" aria-hidden="true" />
                </Button>
              </Link>
              <Link to="/login">
                <Button size="lg" variant="secondary">Sign in</Button>
              </Link>
            </>
          )}
        </div>
      </div>

      <div className="mt-20 grid gap-6 sm:grid-cols-3">
        {features.map((f) => {
          const Icon = f.icon
          return (
            <div
              key={f.title}
              className="flex flex-col rounded-xl border border-gray-200 bg-white p-6 text-left shadow-sm dark:border-gray-800 dark:bg-gray-900"
            >
              <div className="mb-4 inline-flex h-10 w-10 items-center justify-center rounded-lg bg-indigo-50 text-indigo-600 dark:bg-indigo-950/60 dark:text-indigo-400">
                <Icon className="h-5 w-5" aria-hidden="true" />
              </div>
              <h3 className="mb-1.5 text-base font-semibold text-gray-900 dark:text-gray-100">{f.title}</h3>
              <p className="text-sm leading-relaxed text-gray-500 dark:text-gray-400">{f.desc}</p>
            </div>
          )
        })}
      </div>
    </div>
  )
}

export function NotFoundPage() {
  return (
    <div className="flex min-h-[70vh] flex-col items-center justify-center gap-4 px-4 text-center">
      <div className="inline-flex h-16 w-16 items-center justify-center rounded-2xl bg-indigo-50 text-indigo-600 dark:bg-indigo-950/60 dark:text-indigo-400">
        <Compass className="h-8 w-8" aria-hidden="true" />
      </div>
      <h1 className="text-4xl font-bold tracking-tight text-gray-900 dark:text-gray-100">404</h1>
      <p className="text-base text-gray-500 dark:text-gray-400">The page you are looking for does not exist.</p>
      <Link to="/">
        <Button>Back to home</Button>
      </Link>
    </div>
  )
}
