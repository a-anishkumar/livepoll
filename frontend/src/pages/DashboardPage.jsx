import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { getMyPolls, closePoll, deletePoll, downloadPollCSV } from '@/services/polls'
import { Badge, Button, Card, EmptyState, Skeleton } from '@/components/ui'
import { formatDate, totalVotes } from '@/lib/utils'
import { toast } from 'sonner'

function statusVariant(status) {
  if (status === 'active') return 'success'
  if (status === 'closed') return 'error'
  return 'warning'
}

export function DashboardPage() {
  const [polls, setPolls] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(null)

  const load = () => {
    setLoading(true)
    setError(null)
    getMyPolls()
      .then((data) => setPolls(data || []))
      .catch(() => {
        setError('Could not load your polls. Please try again.')
        toast.error('Could not load your polls')
      })
      .finally(() => setLoading(false))
  }

  useEffect(() => {
    load()
  }, [])

  const handleClose = async (id) => {
    try {
      await closePoll(id)
      toast.success('Poll closed')
      load()
    } catch {
      toast.error('Could not close poll')
    }
  }

  const handleDelete = async (id) => {
    if (!window.confirm('Delete this poll? This cannot be undone.')) return
    try {
      await deletePoll(id)
      toast.success('Poll deleted')
      load()
    } catch {
      toast.error('Could not delete poll')
    }
  }

  const copyShareLink = async (id) => {
    const url = `${window.location.origin}/poll/${id}`
    try {
      await navigator.clipboard.writeText(url)
      toast.success('Share link copied!')
    } catch {
      toast.error('Could not copy link')
    }
  }

  if (loading) {
    return (
      <div className="mx-auto max-w-4xl px-4 py-10 space-y-4">
        <div className="flex items-center justify-between">
          <Skeleton className="h-8 w-40" />
          <Skeleton className="h-10 w-28" />
        </div>
        {[1, 2, 3].map((i) => (
          <Skeleton key={i} className="h-32 w-full" />
        ))}
      </div>
    )
  }

  return (
    <div className="mx-auto max-w-4xl px-4 py-10">
      <div className="mb-8 flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-gray-900 dark:text-gray-100">My Polls</h1>
          <p className="text-sm text-gray-500 dark:text-gray-400">
            Manage your live polls, share links, and export results.
          </p>
        </div>
        <Link to="/create">
          <Button>+ New Poll</Button>
        </Link>
      </div>

      {error ? (
        <Card className="p-8 text-center">
          <p className="mb-4 text-sm text-red-600 dark:text-red-400">{error}</p>
          <Button variant="secondary" onClick={load}>Retry</Button>
        </Card>
      ) : polls.length === 0 ? (
        <EmptyState
          title="No polls yet"
          description="Create your first poll and share it with the world."
          action={<Link to="/create"><Button>Create a poll</Button></Link>}
        />
      ) : (
        <div className="space-y-4">
          {polls.map((poll) => {
            const total = poll.total_votes ?? totalVotes(poll.counts)
            return (
              <Card key={poll.id} className="p-5">
                <div className="flex flex-wrap items-start justify-between gap-4">
                  <div className="flex-1 min-w-[220px]">
                    <div className="mb-1.5 flex flex-wrap items-center gap-2">
                      <Badge variant={statusVariant(poll.status)}>{poll.status}</Badge>
                      <Badge variant="default">{poll.type}</Badge>
                      {poll.hide_results && <Badge variant="info">Hidden results</Badge>}
                      {poll.expires_at && (
                        <span className="text-xs text-gray-400">Expires {formatDate(poll.expires_at)}</span>
                      )}
                    </div>
                    <Link
                      to={`/poll/${poll.id}`}
                      className="text-lg font-semibold text-gray-900 hover:text-indigo-600 dark:text-gray-100 dark:hover:text-indigo-400"
                    >
                      {poll.question}
                    </Link>
                    <p className="mt-1 text-sm text-gray-500 dark:text-gray-400">
                      {total} vote{total !== 1 ? 's' : ''} · {poll.options.length} options · Created{' '}
                      {formatDate(poll.created_at)}
                    </p>
                  </div>
                  <div className="flex flex-wrap flex-shrink-0 items-center gap-2">
                    <Button variant="secondary" size="sm" onClick={() => copyShareLink(poll.id)}>
                      Copy Link
                    </Button>
                    <Link to={`/poll/${poll.id}`}>
                      <Button variant="secondary" size="sm">View</Button>
                    </Link>
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => downloadPollCSV(poll.id).catch(() => toast.error('Could not export CSV'))}
                    >
                      CSV
                    </Button>
                    {poll.status === 'active' && (
                      <Button variant="secondary" size="sm" onClick={() => handleClose(poll.id)}>
                        Close
                      </Button>
                    )}
                    <Button variant="danger" size="sm" onClick={() => handleDelete(poll.id)}>
                      Delete
                    </Button>
                  </div>
                </div>
              </Card>
            )
          })}
        </div>
      )}
    </div>
  )
}
