import { Link, useNavigate } from 'react-router-dom'
import { BarChart3, LayoutDashboard, LogOut, Plus } from 'lucide-react'
import { useAuth } from '@/context/AuthContext'
import { ThemeToggle, Button } from '@/components/ui'
import { toast } from 'sonner'

export function Navbar() {
  const { user, logout, isAuthenticated } = useAuth()
  const navigate = useNavigate()

  const handleLogout = async () => {
    await logout()
    toast.success('Logged out')
    navigate('/login')
  }

  return (
    <header className="sticky top-0 z-40 border-b border-gray-200 bg-white/85 backdrop-blur dark:border-gray-800 dark:bg-gray-950/85">
      <div className="mx-auto flex h-16 max-w-6xl items-center justify-between px-4 sm:px-6">
        <Link
          to="/"
          className="inline-flex items-center gap-2.5 text-lg font-bold tracking-tight text-gray-900 dark:text-gray-100"
        >
          <span className="inline-flex h-9 w-9 items-center justify-center rounded-lg bg-indigo-600 text-white shadow-sm">
            <BarChart3 className="h-5 w-5" aria-hidden="true" />
          </span>
          <span>LivePoll</span>
        </Link>

        <nav className="flex items-center gap-2 sm:gap-3" aria-label="Main navigation">
          <ThemeToggle />
          {isAuthenticated ? (
            <>
              <Link to="/dashboard">
                <Button variant="ghost" size="sm" className="gap-1.5">
                  <LayoutDashboard className="h-4 w-4" aria-hidden="true" />
                  <span>Dashboard</span>
                </Button>
              </Link>
              <Link to="/create">
                <Button size="sm" className="gap-1.5">
                  <Plus className="h-4 w-4" aria-hidden="true" />
                  <span>New Poll</span>
                </Button>
              </Link>
              <div className="ml-1 flex items-center gap-2 border-l border-gray-200 pl-3 dark:border-gray-800">
                <span className="hidden sm:inline text-sm font-medium text-gray-600 dark:text-gray-400">
                  @{user?.username}
                </span>
                <Button variant="ghost" size="sm" onClick={handleLogout} className="gap-1.5">
                  <LogOut className="h-4 w-4" aria-hidden="true" />
                  <span className="hidden sm:inline">Logout</span>
                </Button>
              </div>
            </>
          ) : (
            <>
              <Link to="/login">
                <Button variant="ghost" size="sm">Sign in</Button>
              </Link>
              <Link to="/signup">
                <Button size="sm">Get started</Button>
              </Link>
            </>
          )}
        </nav>
      </div>
    </header>
  )
}
