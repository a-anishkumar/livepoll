import { useState } from 'react'
import { QRCodeSVG } from 'qrcode.react'
import { Button, Card } from '@/components/ui'
import { toast } from 'sonner'

export function SharePanel({ pollId }) {
  const url = `${window.location.origin}/poll/${pollId}`
  const [copied, setCopied] = useState(false)

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(url)
      setCopied(true)
      toast.success('Link copied to clipboard!')
      setTimeout(() => setCopied(false), 2000)
    } catch {
      toast.error('Could not copy link')
    }
  }

  return (
    <Card className="p-6">
      <h3 className="mb-4 font-semibold text-gray-900 dark:text-gray-100">Share this poll</h3>
      <div className="flex flex-col items-center gap-4">
        <div className="rounded-xl bg-white p-3 shadow-sm ring-1 ring-gray-200 dark:ring-gray-700">
          <QRCodeSVG
            value={url}
            size={160}
            bgColor="#ffffff"
            fgColor="#111827"
            aria-label="QR code for poll share link"
          />
        </div>
        <div className="flex w-full items-center gap-2">
          <input
            readOnly
            value={url}
            aria-label="Poll share link"
            onClick={(e) => e.currentTarget.select()}
            className="flex-1 rounded-lg border border-gray-300 bg-gray-50 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-800 dark:text-gray-100"
          />
          <Button size="sm" onClick={copy}>
            {copied ? '✓ Copied' : 'Copy'}
          </Button>
        </div>
      </div>
    </Card>
  )
}
