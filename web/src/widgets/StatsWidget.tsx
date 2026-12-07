import { useEffect, useState } from 'react'
import { useOverlayState } from '../useOverlayState'
import { ClockIcon, EyeIcon } from '../components/icons'
import { param } from '../config'

function formatUptime(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 1000))
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = total % 60
  const pad = (n: number) => n.toString().padStart(2, '0')
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${m}:${pad(s)}`
}

/**
 * Live-Status, Uptime (tickt clientseitig) und Zuschauer.
 * Parameter: show=uptime,viewers,game (Standard: uptime,viewers).
 */
export function StatsWidget() {
  const { stream } = useOverlayState()
  const show = new Set(param('show', 'uptime,viewers').split(',').map((s) => s.trim()))

  // Einmal pro Sekunde ticken, damit die Uptime zwischen den Polls weiterläuft.
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(id)
  }, [])

  if (!stream || !stream.live) {
    return (
      <div className="card stats stats--offline">
        <span className="dot" />
        <span className="stats__label">Offline</span>
      </div>
    )
  }

  return (
    <div className="card stats">
      <span className="stats__live">
        <span className="dot dot--live" />
        LIVE
      </span>
      {show.has('uptime') && (
        <span className="stats__item">
          <ClockIcon />
          <span className="num">{formatUptime(now - Date.parse(stream.startedAt))}</span>
        </span>
      )}
      {show.has('viewers') && (
        <span className="stats__item">
          <EyeIcon />
          <span className="num">{stream.viewers.toLocaleString('de-DE')}</span>
        </span>
      )}
      {show.has('game') && stream.game && <span className="stats__item stats__game">{stream.game}</span>}
    </div>
  )
}
