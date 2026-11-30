import { useEffect, useState, useCallback } from 'react'
import { useParams, Link } from 'react-router-dom'
import { getPoll, castVote, downloadPollCSV } from '@/services/polls'
import { useWebSocket } from '@/hooks/useWebSocket'
import { useAuth } from '@/context/AuthContext'
import {
  Badge, Button, Card, LiveIndicator, ProgressBar, Skeleton
} from '@/components/ui'
import { SharePanel } from '@/components/SharePanel'
import { percentage, totalVotes, timeUntil } from '@/lib/utils'
import { toast } from 'sonner'

const VOTED_KEY = (pollId) => `livepoll:voted:${pollId}`

export function PollPage() {
  const { id } = useParams()
  const { user } = useAuth()

  const [poll, setPoll] = useState(null)
  const [counts, setCounts] = useState({})
  const [viewersNow, setViewersNow] = useState(0)
  const [totalVoteCount, setTotalVoteCount] = useState(0)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(null)

  // Track selections (UI state only; server enforces once)
  const [selectedOptions, setSelectedOptions] = useState(() => new Set())
  const [hasVoted, setHasVoted] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  const fetchPoll = useCallback(() => {
    if (!id) return
    setLoading(true)
    setError(null)
    getPoll(id)
      .then((p) => {
        setPoll(p)
        setCounts(p.counts || {})
        setViewersNow(p.viewers_now || 0)
        setTotalVoteCount(p.total_votes ?? totalVotes(p.counts || {}))
        if (p.has_voted) {
          setHasVoted(true)
          localStorage.setItem(VOTED_KEY(id), '1')
        }
      })
      .catch((err) => {
        const status = err?.response?.status
        if (status === 404 || status === 400) setError('Poll not found')
        else setError('Failed to load poll')
      })
      .finally(() => setLoading(false))
  }, [id])

  // Load poll on mount
  useEffect(() => {
    if (!id) return
    fetchPoll()

    if (localStorage.getItem(VOTED_KEY(id))) {
      setHasVoted(true)
    } else {
      setHasVoted(false)
    }
    setSelectedOptions(new Set())
  }, [id, fetchPoll])

  // WebSocket updates
  const handleWS = useCallback((msg) => {
    if (msg.type === 'update') {
      if (!msg.results_hidden && msg.counts) {
        setCounts(msg.counts)
        setTotalVoteCount(msg.total_votes ?? totalVotes(msg.counts))
      }
      if (typeof msg.viewers_now === 'number') {
        setViewersNow(msg.viewers_now)
      }
    } else if (msg.type === 'status') {
      setPoll((prev) => (prev ? { ...prev, status: msg.status } : prev))
      if (msg.counts) {
        setCounts(msg.counts)
        setTotalVoteCount(msg.total_votes ?? totalVotes(msg.counts))
      }
      if (typeof msg.viewers_now === 'number') {
        setViewersNow(msg.viewers_now)
      }
      if (msg.status === 'closed') {
        toast.info('This poll was closed by the creator')
      }
    } else if (msg.type === 'deleted') {
      setPoll(null)
      setError('Poll not found')
      toast.error('This poll was deleted by the creator')
    } else if (msg.type === 'viewers') {
      setViewersNow(msg.viewers_now ?? 0)
    }
  }, [])

  const { status: wsStatus, reconnect } = useWebSocket({
    pollId: poll ? id : null,
    onMessage: handleWS,
  })

  // Vote submission
  const handleVote = useCallback(async () => {
    if (!poll || !id || selectedOptions.size === 0) return
    setSubmitting(true)
    try {
      const result = await castVote(id, Array.from(selectedOptions))
      setCounts(result.counts || {})
      setTotalVoteCount(result.total_votes ?? totalVotes(result.counts || {}))
      setViewersNow(result.viewers_now ?? viewersNow)
      setHasVoted(true)
      localStorage.setItem(VOTED_KEY(id), '1')
      toast.success('Vote cast! 🎉')
    } catch (err) {
      const status = err?.response?.status
      const msg = err?.response?.data?.error
      if (status === 409) {
        if (msg?.toLowerCase().includes('closed')) {
          setPoll((prev) => (prev ? { ...prev, status: 'closed' } : prev))
          toast.error('This poll has been closed')
        } else {
          setHasVoted(true)
          localStorage.setItem(VOTED_KEY(id), '1')
          toast.info('You already voted on this poll')
        }
      } else if (status === 410) {
        setPoll((prev) => (prev ? { ...prev, status: 'expired' } : prev))
        toast.error('This poll has expired')
      } else if (status === 429) {
        toast.error('Too many votes — slow down!')
      } else {
        toast.error(msg || 'Failed to submit vote')
      }
    } finally {
      setSubmitting(false)
    }
  }, [poll, id, selectedOptions, viewersNow])

  const toggleOption = (optId) => {
    if (hasVoted || poll?.status !== 'active') return
    setSelectedOptions((prev) => {
      const next = new Set(prev)
      if (poll?.type === 'single') {
        next.clear()
        next.add(optId)
      } else {
        if (next.has(optId)) next.delete(optId)
        else next.add(optId)
      }
      return next
    })
  }

  // ---- Render states ----

  if (loading) {
    return (
      <div className="mx-auto max-w-2xl px-4 py-10 space-y-4">
        <Skeleton className="h-8 w-3/4" />
        {[1, 2, 3].map((i) => (
          <Skeleton key={i} className="h-14" />
        ))}
      </div>
    )
  }

  if (error || !poll) {
    return (
      <div className="flex min-h-[60vh] flex-col items-center justify-center gap-4 text-center px-4">
        <div className="text-5xl" aria-hidden="true">{error === 'Poll not found' ? '🔍' : '⚠️'}</div>
        <h2 className="text-xl font-semibold text-gray-900 dark:text-gray-100">{error || 'Something went wrong'}</h2>
        <p className="text-gray-500 dark:text-gray-400">
          {error === 'Poll not found'
            ? "This poll doesn't exist or has been deleted."
            : 'Check your network connection and try again.'}
        </p>
        <div className="flex gap-3">
          {error !== 'Poll not found' && (
            <Button variant="secondary" onClick={fetchPoll}>Retry</Button>
          )}
          <Link to="/"><Button>Go home</Button></Link>
        </div>
      </div>
    )
  }

  const isOwner = user?.id === poll.creator_id
  const isClosed = poll.status === 'closed'
  const isExpired = poll.status === 'expired'
  const isActive = poll.status === 'active'
  const showResults = hasVoted || !poll.hide_results || !isActive || isOwner

  // Find winning option
  const maxCount = Math.max(...Object.values(counts), 0)

  return (
    <div className="mx-auto max-w-2xl px-4 py-10">
      {/* Header */}
      <div className="mb-6">
        <div className="mb-3 flex flex-wrap items-center gap-2">
          <Badge variant={isActive ? 'success' : isExpired ? 'warning' : 'error'}>
            {poll.status}
          </Badge>
          <Badge variant="default">{poll.type === 'multiple' ? 'Multiple choice' : 'Single choice'}</Badge>
          <div className="ml-auto flex items-center gap-3">
            <LiveIndicator status={wsStatus} />
            {wsStatus === 'disconnected' && (
              <button
                type="button"
                onClick={reconnect}
                className="text-xs font-medium text-indigo-600 hover:underline dark:text-indigo-400"
              >
                Reconnect
              </button>
            )}
            <span className="flex items-center gap-1 text-xs text-gray-500 dark:text-gray-400">
              <span aria-hidden="true">👁</span> {viewersNow} watching
            </span>
          </div>
        </div>

        <h1 className="text-2xl font-bold text-gray-900 dark:text-gray-100">{poll.question}</h1>

        {poll.expires_at && isActive && (
          <p className="mt-2 text-sm text-amber-600 dark:text-amber-400">⏰ {timeUntil(poll.expires_at)}</p>
        )}
        {isClosed && <p className="mt-2 text-sm text-red-500">This poll has been closed by the creator.</p>}
        {isExpired && <p className="mt-2 text-sm text-amber-500">This poll has expired.</p>}
      </div>

      {/* Options */}
      <Card className="mb-6 p-6">
        <div className="space-y-4">
          {poll.options.map((opt) => {
            const count = counts[opt.id] ?? 0
            const pct = percentage(count, totalVoteCount)
            const isWinning = count === maxCount && maxCount > 0
            const isSelected = selectedOptions.has(opt.id)

            return (
              <div key={opt.id}>
                <button
                  type="button"
                  onClick={() => toggleOption(opt.id)}
                  disabled={hasVoted || !isActive}
                  className={`mb-2 flex w-full items-center justify-between rounded-lg border-2 px-4 py-3 text-left text-sm font-medium transition-all
                    ${isSelected
                      ? 'border-indigo-500 bg-indigo-50 text-indigo-700 dark:bg-indigo-900/20 dark:text-indigo-300'
                      : 'border-gray-200 text-gray-700 hover:border-gray-300 dark:border-gray-700 dark:text-gray-300 dark:hover:border-gray-600'
                    }
                    ${hasVoted || !isActive ? 'cursor-default' : 'cursor-pointer'}`}
                  aria-pressed={isSelected}
                >
                  <span className="flex items-center gap-2">
                    {isSelected && <span aria-hidden="true">✓</span>}
                    {opt.text}
                  </span>
                  {showResults && (
                    <span className="text-xs text-gray-500 dark:text-gray-400">
                      {count.toLocaleString()} vote{count !== 1 ? 's' : ''}
                    </span>
                  )}
                </button>

                {showResults && (
                  <ProgressBar percentage={pct} selected={isSelected} winning={isWinning} />
                )}
              </div>
            )
          })}
        </div>

        {/* Vote button */}
        {isActive && !hasVoted && (
          <div className="mt-6">
            <Button
              className="w-full"
              size="lg"
              loading={submitting}
              disabled={selectedOptions.size === 0}
              onClick={handleVote}
            >
              {submitting ? 'Submitting…' : 'Cast Vote'}
            </Button>
            {poll.hide_results && !hasVoted && (
              <p className="mt-2 text-center text-xs text-gray-400">Results are hidden until you vote</p>
            )}
          </div>
        )}

        {hasVoted && (
          <div className="mt-4 rounded-lg bg-emerald-50 p-3 text-center text-sm font-medium text-emerald-700 dark:bg-emerald-900/20 dark:text-emerald-400">
            ✓ You voted on this poll
          </div>
        )}
      </Card>

      {/* Stats */}
      {showResults && (
        <div className="mb-6 flex gap-4 text-center">
          <Card className="flex-1 p-4">
            <div className="text-2xl font-bold text-gray-900 dark:text-gray-100">{totalVoteCount}</div>
            <div className="text-xs text-gray-500 dark:text-gray-400">Total votes</div>
          </Card>
          <Card className="flex-1 p-4">
            <div className="text-2xl font-bold text-gray-900 dark:text-gray-100">{viewersNow}</div>
            <div className="text-xs text-gray-500 dark:text-gray-400">Watching now</div>
          </Card>
          <Card className="flex-1 p-4">
            <div className="text-2xl font-bold text-gray-900 dark:text-gray-100">{poll.options.length}</div>
            <div className="text-xs text-gray-500 dark:text-gray-400">Options</div>
          </Card>
        </div>
      )}

      {/* Owner actions */}
      {isOwner && (
        <div className="mb-6 flex gap-3">
          <Button
            variant="secondary"
            size="sm"
            onClick={() => downloadPollCSV(poll.id).catch(() => toast.error('Could not export CSV'))}
          >
            ⬇ Export CSV
          </Button>
        </div>
      )}

      {/* Share */}
      <SharePanel pollId={poll.id} />
    </div>
  )
}
