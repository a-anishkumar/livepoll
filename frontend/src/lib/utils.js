import { clsx } from 'clsx'
import { twMerge } from 'tailwind-merge'

export function cn(...inputs) {
  return twMerge(clsx(inputs))
}

export function totalVotes(counts = {}) {
  return Object.values(counts).reduce((a, b) => a + b, 0)
}

export function percentage(count, total) {
  if (total === 0) return 0
  return Math.round((count / total) * 1000) / 10
}

export function formatDate(iso) {
  return new Date(iso).toLocaleString()
}

export function timeUntil(iso) {
  const diff = new Date(iso).getTime() - Date.now()
  if (diff <= 0) return 'Expired'
  const h = Math.floor(diff / 3600000)
  const m = Math.floor((diff % 3600000) / 60000)
  if (h > 0) return `${h}h ${m}m remaining`
  return `${m}m remaining`
}
