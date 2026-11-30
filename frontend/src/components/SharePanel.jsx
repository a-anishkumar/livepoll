import { useState } from 'react'
import { Check, Copy, Share2 } from 'lucide-react'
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
      toast.success('Link copied to clipboard')
      setTimeout(() => setCopied(false), 2000)
    } catch {
      toast.error('Could not copy link')
    }
  }

  return (
    <Card className="p-6">
      <div className="mb-5 flex items-center gap-2">
        <Share2 className="h-4 w-4 text-indigo-600 dark:text-indigo-400" aria-hidden="true" />
        <h3 className="font-semibold text-gray-900 dark:text-gray-100">Share this poll</h3>
      </div>
      <div className="flex flex-col items-center gap-5 sm:flex-row sm:items-center">
        <div className="shrink-0 rounded-xl bg-white p-3 shadow-sm ring-1 ring-gray-200 dark:ring-gray-700">
          <QRCodeSVG
            value={url}
            size={136}
            bgColor="#ffffff"
            fgColor="#111827"
            aria-label="QR code for poll share link"
          />
        </div>
        <div className="w-full space-y-2">
          <p className="text-sm text-gray-600 dark:text-gray-400">
            Share this link or let participants scan the QR code to vote immediately without logging in.
          </p>
          <div className="flex w-full items-center gap-2">
            <input
              readOnly
              value={url}
              aria-label="Poll share link"
              onClick={(e) => e.currentTarget.select()}
              className="min-w-0 flex-1 rounded-lg border border-gray-300 bg-gray-50 px-3 py-2 text-sm text-gray-800 dark:border-gray-700 dark:bg-gray-800 dark:text-gray-100"
            />
            <Button size="md" onClick={copy} className="shrink-0 gap-1.5">
              {copied ? (
                <>
                  <Check className="h-4 w-4" aria-hidden="true" />
                  <span>Copied</span>
                </>
              ) : (
                <>
                  <Copy className="h-4 w-4" aria-hidden="true" />
                  <span>Copy</span>
                </>
              )}
            </Button>
          </div>
        </div>
      </div>
    </Card>
  )
}
