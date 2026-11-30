import * as React from 'react'
import { BarChart3, Loader2, Moon, Sun } from 'lucide-react'
import { cn } from '@/lib/utils'

// ---- Button ----
export const Button = React.forwardRef(
  ({ className, variant = 'primary', size = 'md', loading, children, disabled, ...props }, ref) => {
    const base =
      'inline-flex items-center justify-center rounded-lg font-medium transition-all focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-offset-2 disabled:pointer-events-none disabled:opacity-50'
    const variants = {
      primary: 'bg-indigo-600 text-white shadow-sm hover:bg-indigo-700 focus-visible:ring-indigo-500',
      secondary:
        'bg-gray-100 text-gray-900 hover:bg-gray-200 dark:bg-gray-800 dark:text-gray-100 dark:hover:bg-gray-700 focus-visible:ring-gray-500',
      ghost: 'hover:bg-gray-100 dark:hover:bg-gray-800 text-gray-700 dark:text-gray-300',
      danger: 'bg-red-600 text-white shadow-sm hover:bg-red-700 focus-visible:ring-red-500',
    }
    const sizes = {
      sm: 'h-8 px-3 text-sm',
      md: 'h-10 px-4 text-sm',
      lg: 'h-11 px-6 text-base',
    }
    return (
      <button
        ref={ref}
        className={cn(base, variants[variant], sizes[size], className)}
        disabled={disabled || loading}
        {...props}
      >
        {loading && <Loader2 className="mr-2 h-4 w-4 animate-spin" aria-hidden="true" />}
        {children}
      </button>
    )
  }
)
Button.displayName = 'Button'

// ---- Input ----
export const Input = React.forwardRef(
  ({ className, label, error, id, ...props }, ref) => {
    const inputId = id || label?.toLowerCase().replace(/\s+/g, '-')
    return (
      <div className="space-y-1.5">
        {label && (
          <label htmlFor={inputId} className="block text-sm font-medium text-gray-700 dark:text-gray-300">
            {label}
          </label>
        )}
        <input
          ref={ref}
          id={inputId}
          className={cn(
            'block w-full rounded-lg border border-gray-300 bg-white px-3 py-2 text-sm text-gray-900 placeholder-gray-400',
            'focus:border-indigo-500 focus:outline-none focus:ring-1 focus:ring-indigo-500',
            'dark:border-gray-700 dark:bg-gray-800 dark:text-gray-100 dark:placeholder-gray-500',
            'dark:focus:border-indigo-400 dark:focus:ring-indigo-400',
            error && 'border-red-500 focus:border-red-500 focus:ring-red-500',
            className
          )}
          aria-invalid={!!error}
          aria-describedby={error ? `${inputId}-error` : undefined}
          {...props}
        />
        {error && (
          <p id={`${inputId}-error`} className="text-xs text-red-600 dark:text-red-400" role="alert">
            {error}
          </p>
        )}
      </div>
    )
  }
)
Input.displayName = 'Input'

// ---- Card ----
export function Card({ className, children }) {
  return (
    <div className={cn('rounded-xl border border-gray-200 bg-white shadow-sm dark:border-gray-800 dark:bg-gray-900', className)}>
      {children}
    </div>
  )
}

// ---- Badge ----
export function Badge({ variant = 'default', children, className }) {
  const variants = {
    default: 'bg-gray-100 text-gray-700 dark:bg-gray-800 dark:text-gray-300',
    success: 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-400',
    warning: 'bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-400',
    error: 'bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-400',
    info: 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400',
  }
  return (
    <span className={cn('inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium capitalize', variants[variant], className)}>
      {children}
    </span>
  )
}

// ---- Skeleton ----
export function Skeleton({ className }) {
  return <div className={cn('animate-pulse rounded-md bg-gray-200 dark:bg-gray-800', className)} />
}

// ---- LiveIndicator ----
export function LiveIndicator({ status }) {
  return (
    <span className="inline-flex items-center gap-1.5 text-xs font-medium" aria-live="polite">
      <span
        className={cn('h-2 w-2 rounded-full', {
          'bg-emerald-500 animate-pulse': status === 'connected',
          'bg-amber-500 animate-pulse': status === 'connecting' || status === 'reconnecting',
          'bg-gray-400': status === 'disconnected',
        })}
      />
      {status === 'connected' && <span className="text-emerald-600 dark:text-emerald-400">Live</span>}
      {(status === 'connecting' || status === 'reconnecting') && (
        <span className="text-amber-600 dark:text-amber-400">Reconnecting...</span>
      )}
      {status === 'disconnected' && <span className="text-gray-500 dark:text-gray-400">Offline</span>}
    </span>
  )
}

// ---- ProgressBar ----
export function ProgressBar({ percentage, selected, winning }) {
  const clamped = Math.min(Math.max(percentage, 0), 100)
  return (
    <div className="relative h-8 w-full overflow-hidden rounded-lg bg-gray-100 dark:bg-gray-800">
      <div
        className={cn(
          'h-full rounded-lg transition-all duration-700 ease-out',
          winning ? 'bg-indigo-600/90' : 'bg-indigo-200 dark:bg-indigo-800/80',
          selected && 'ring-1 ring-inset ring-indigo-500'
        )}
        style={{ width: `${clamped}%` }}
        role="progressbar"
        aria-valuenow={clamped}
        aria-valuemin={0}
        aria-valuemax={100}
      />
      <span className="absolute inset-0 flex items-center px-3 text-xs font-semibold tabular-nums text-gray-900 dark:text-gray-100">
        {percentage.toFixed(1)}%
      </span>
    </div>
  )
}

// ---- ThemeToggle ----
export function ThemeToggle() {
  const [dark, setDark] = React.useState(() => {
    if (typeof window === 'undefined') return false
    return (
      document.documentElement.classList.contains('dark') ||
      (!localStorage.getItem('theme') && window.matchMedia('(prefers-color-scheme: dark)').matches)
    )
  })

  const toggle = () => {
    const next = !dark
    setDark(next)
    document.documentElement.classList.toggle('dark', next)
    localStorage.setItem('theme', next ? 'dark' : 'light')
  }

  return (
    <button
      onClick={toggle}
      aria-label="Toggle dark mode"
      className="inline-flex h-9 w-9 items-center justify-center rounded-lg text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-800 transition-colors"
      type="button"
    >
      {dark ? (
        <Sun className="h-4 w-4 text-amber-400" aria-hidden="true" />
      ) : (
        <Moon className="h-4 w-4" aria-hidden="true" />
      )}
    </button>
  )
}

// ---- EmptyState ----
export function EmptyState({ title, description, action }) {
  return (
    <Card className="flex flex-col items-center justify-center px-6 py-16 text-center">
      <div className="mb-4 inline-flex h-14 w-14 items-center justify-center rounded-2xl bg-indigo-50 text-indigo-600 dark:bg-indigo-950/60 dark:text-indigo-400">
        <BarChart3 className="h-7 w-7" aria-hidden="true" />
      </div>
      <h3 className="text-lg font-semibold text-gray-900 dark:text-gray-100">{title}</h3>
      {description && <p className="mt-1.5 max-w-sm text-sm text-gray-500 dark:text-gray-400">{description}</p>}
      {action && <div className="mt-6">{action}</div>}
    </Card>
  )
}

// ---- Spinner ----
export function Spinner({ size = 'md' }) {
  const sizes = { sm: 'h-4 w-4', md: 'h-8 w-8', lg: 'h-12 w-12' }
  return <Loader2 className={cn('animate-spin text-indigo-600', sizes[size])} aria-label="Loading" />
}
