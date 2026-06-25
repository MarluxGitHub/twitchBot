import { useEffect, useState } from 'react'
import { useOverlayState } from '../useOverlayState'

function formatUptime(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 1000))
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = total % 60
  const pad = (n: number) => n.toString().padStart(2, '0')
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${m}:${pad(s)}`
}

/** StatsWidget shows live status, uptime (ticking client-side) and viewers. */
export function StatsWidget() {
  const { stream } = useOverlayState()

  // Tick once a second so uptime advances smoothly between stats polls.
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(id)
  }, [])

  if (!stream || !stream.live) {
    return (
      <div className="stats">
        <span className="stats__offline">● Offline</span>
      </div>
    )
  }

  const uptime = formatUptime(now - Date.parse(stream.startedAt))
  return (
    <div className="stats">
      <span className="stats__item stats__live">● LIVE</span>
      <span className="stats__item">⏱ {uptime}</span>
      <span className="stats__item">👁 {stream.viewers}</span>
    </div>
  )
}
