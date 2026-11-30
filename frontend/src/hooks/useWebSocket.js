import { useEffect, useRef, useState, useCallback } from 'react'

function getWsBaseUrl() {
  if (import.meta.env.VITE_WS_URL) {
    return import.meta.env.VITE_WS_URL.replace(/\/$/, '')
  }
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  return `${protocol}//${window.location.host}`
}

/**
 * useWebSocket connects to /ws/poll/:pollId and automatically reconnects
 * with exponential backoff (capped at 30s). Cleans up on unmount.
 */
export function useWebSocket({ pollId, onMessage }) {
  const [status, setStatus] = useState('disconnected')
  const wsRef = useRef(null)
  const retryRef = useRef(null)
  const retryCountRef = useRef(0)
  const unmountedRef = useRef(false)
  const onMessageRef = useRef(onMessage)
  onMessageRef.current = onMessage

  const connect = useCallback(() => {
    if (!pollId || unmountedRef.current) return
    if (wsRef.current?.readyState === WebSocket.OPEN) return

    const token = localStorage.getItem('livepoll_token')
    const query = token ? `?token=${encodeURIComponent(token)}` : ''
    const url = `${getWsBaseUrl()}/ws/poll/${pollId}${query}`
    setStatus(retryCountRef.current === 0 ? 'connecting' : 'reconnecting')

    const ws = new WebSocket(url)
    wsRef.current = ws

    ws.onopen = () => {
      if (unmountedRef.current) {
        ws.close()
        return
      }
      retryCountRef.current = 0
      setStatus('connected')
    }

    ws.onmessage = (ev) => {
      try {
        const msg = JSON.parse(ev.data)
        onMessageRef.current(msg)
      } catch {
        // Ignore malformed frames
      }
    }

    ws.onclose = () => {
      if (unmountedRef.current) {
        setStatus('disconnected')
        return
      }
      if (retryCountRef.current > 10) {
        setStatus('disconnected')
        return
      }
      // Exponential back-off: 1s, 2s, 4s, ... capped at 30s
      const delay = Math.min(1000 * Math.pow(2, retryCountRef.current), 30_000)
      retryCountRef.current++
      setStatus('reconnecting')
      retryRef.current = setTimeout(connect, delay)
    }

    ws.onerror = () => ws.close()
  }, [pollId])

  useEffect(() => {
    if (!pollId) return
    unmountedRef.current = false
    retryCountRef.current = 0
    connect()

    const handleOnline = () => {
      if (wsRef.current?.readyState !== WebSocket.OPEN) {
        if (retryRef.current) clearTimeout(retryRef.current)
        retryCountRef.current = 0
        connect()
      }
    }
    window.addEventListener('online', handleOnline)

    return () => {
      unmountedRef.current = true
      window.removeEventListener('online', handleOnline)
      if (retryRef.current) clearTimeout(retryRef.current)
      wsRef.current?.close()
      setStatus('disconnected')
    }
  }, [pollId, connect])

  return { status, reconnect: connect }
}
