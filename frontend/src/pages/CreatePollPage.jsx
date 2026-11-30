import { useState, useCallback } from 'react'
import { useNavigate } from 'react-router-dom'
import { createPoll } from '@/services/polls'
import { Input, Button, Card } from '@/components/ui'
import { toast } from 'sonner'

function getMinLocalDateTime() {
  const d = new Date(Date.now() + 60000)
  const pad = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

export function CreatePollPage() {
  const navigate = useNavigate()
  const [question, setQuestion] = useState('')
  const [options, setOptions] = useState(['', ''])
  const [pollType, setPollType] = useState('single')
  const [hideResults, setHideResults] = useState(false)
  const [expiresAt, setExpiresAt] = useState('')
  const [errors, setErrors] = useState({})
  const [loading, setLoading] = useState(false)

  const addOption = () => {
    if (options.length < 10) setOptions((o) => [...o, ''])
  }

  const removeOption = (i) => {
    if (options.length > 2) setOptions((o) => o.filter((_, idx) => idx !== i))
  }

  const updateOption = (i, val) => {
    setOptions((o) => o.map((v, idx) => (idx === i ? val : v)))
  }

  const handleSubmit = useCallback(async (e) => {
    e.preventDefault()
    setErrors({})
    setLoading(true)

    try {
      const poll = await createPoll({
        question: question.trim(),
        options: options.map((o) => o.trim()).filter(Boolean),
        type: pollType,
        hide_results: hideResults,
        expires_at: expiresAt ? new Date(expiresAt).toISOString() : undefined,
      })
      toast.success('Poll created!')
      navigate(`/poll/${poll.id}`)
    } catch (err) {
      const data = err?.response?.data
      if (data?.fields) {
        setErrors(data.fields)
      } else {
        setErrors({ general: data?.error || 'Failed to create poll' })
      }
    } finally {
      setLoading(false)
    }
  }, [question, options, pollType, hideResults, expiresAt, navigate])

  return (
    <div className="mx-auto max-w-2xl px-4 py-10">
      <h1 className="mb-8 text-2xl font-bold text-gray-900 dark:text-gray-100">Create a Poll</h1>

      <form onSubmit={handleSubmit} className="space-y-6" noValidate>
        {errors.general && (
          <div role="alert" className="rounded-lg bg-red-50 p-3 text-sm text-red-600 dark:bg-red-900/20 dark:text-red-400">
            {errors.general}
          </div>
        )}

        <Card className="p-6 space-y-4">
          <Input
            label="Question"
            placeholder="What do you want to ask?"
            value={question}
            onChange={(e) => setQuestion(e.target.value)}
            error={errors.question}
            maxLength={300}
            required
          />
          <p className="text-right text-xs text-gray-400">{question.trim().length}/300</p>
        </Card>

        {/* Options */}
        <Card className="p-6">
          <div className="mb-4 flex items-center justify-between">
            <h2 className="font-medium text-gray-900 dark:text-gray-100">
              Options <span className="text-sm text-gray-400">({options.length}/10)</span>
            </h2>
            <Button type="button" variant="secondary" size="sm" onClick={addOption} disabled={options.length >= 10}>
              + Add option
            </Button>
          </div>

          {errors.options && (
            <p role="alert" className="mb-3 text-xs text-red-600 dark:text-red-400">{errors.options}</p>
          )}

          <div className="space-y-3">
            {options.map((opt, i) => (
              <div key={i} className="space-y-1">
                <div className="flex items-center gap-2">
                  <span className="w-6 text-center text-sm text-gray-400">{i + 1}</span>
                  <input
                    type="text"
                    placeholder={`Option ${i + 1}`}
                    value={opt}
                    maxLength={150}
                    onChange={(e) => updateOption(i, e.target.value)}
                    className={`flex-1 rounded-lg border px-3 py-2 text-sm
                      border-gray-300 bg-white dark:border-gray-600 dark:bg-gray-800 dark:text-gray-100
                      focus:border-indigo-500 focus:outline-none focus:ring-1 focus:ring-indigo-500
                      ${errors[`options[${i}]`] ? 'border-red-500' : ''}`}
                    aria-label={`Option ${i + 1}`}
                  />
                  {options.length > 2 && (
                    <button
                      type="button"
                      onClick={() => removeOption(i)}
                      className="rounded px-2 py-1 text-gray-400 hover:bg-gray-100 hover:text-red-600 dark:hover:bg-gray-700"
                      aria-label={`Remove option ${i + 1}`}
                    >
                      ×
                    </button>
                  )}
                </div>
                {errors[`options[${i}]`] && (
                  <p className="ml-8 text-xs text-red-600 dark:text-red-400">{errors[`options[${i}]`]}</p>
                )}
              </div>
            ))}
          </div>
        </Card>

        {/* Settings */}
        <Card className="p-6 space-y-4">
          <h2 className="font-medium text-gray-900 dark:text-gray-100">Settings</h2>

          {/* Poll type */}
          <div>
            <label className="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">Poll type</label>
            <div className="flex gap-3">
              {['single', 'multiple'].map((t) => (
                <button
                  key={t}
                  type="button"
                  onClick={() => setPollType(t)}
                  className={`flex-1 rounded-lg border-2 p-3 text-sm font-medium transition-colors
                    ${pollType === t
                      ? 'border-indigo-500 bg-indigo-50 text-indigo-700 dark:bg-indigo-900/20 dark:text-indigo-300'
                      : 'border-gray-200 text-gray-600 hover:border-gray-300 dark:border-gray-700 dark:text-gray-400'
                    }`}
                >
                  {t === 'single' ? '◉ Single choice' : '☑ Multiple choice'}
                </button>
              ))}
            </div>
          </div>

          {/* Hide results */}
          <div className="flex items-center justify-between">
            <div>
              <p className="text-sm font-medium text-gray-700 dark:text-gray-300">Hide results until voted</p>
              <p className="text-xs text-gray-400">Voters must vote before seeing results</p>
            </div>
            <button
              type="button"
              role="switch"
              aria-checked={hideResults}
              aria-label="Hide results until voted"
              onClick={() => setHideResults((h) => !h)}
              className={`relative h-6 w-11 rounded-full transition-colors ${hideResults ? 'bg-indigo-600' : 'bg-gray-200 dark:bg-gray-700'}`}
            >
              <span className={`absolute top-0.5 h-5 w-5 rounded-full bg-white shadow transition-transform ${hideResults ? 'translate-x-5' : 'translate-x-0.5'}`} />
            </button>
          </div>

          {/* Expiry */}
          <div>
            <label htmlFor="poll-expiry" className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
              Expiry (optional)
            </label>
            <input
              id="poll-expiry"
              type="datetime-local"
              value={expiresAt}
              onChange={(e) => setExpiresAt(e.target.value)}
              min={getMinLocalDateTime()}
              className="rounded-lg border border-gray-300 bg-white px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-800 dark:text-gray-100 focus:outline-none focus:ring-1 focus:ring-indigo-500"
            />
            {errors.expires_at && <p className="mt-1 text-xs text-red-600 dark:text-red-400">{errors.expires_at}</p>}
          </div>
        </Card>

        <div className="flex gap-4">
          <Button type="submit" size="lg" loading={loading} className="flex-1">
            Create Poll
          </Button>
          <Button type="button" variant="secondary" size="lg" onClick={() => navigate(-1)}>
            Cancel
          </Button>
        </div>
      </form>
    </div>
  )
}
