import { useEffect, useState } from 'react'
import { useEventStream } from '../useEventStream'
import { numParam, param, isDemo } from '../config'
import { alertInfo } from '../alertInfo'
import type { Alert, RecentAlert } from '../types'

/**
 * Event-Ticker: die letzten Ereignisse als kompakte Liste, neueste oben.
 * Parameter: max (Anzahl, Standard 5).
 */
export function EventsWidget() {
  const max = Math.max(1, numParam('max', 5))
  const [items, setItems] = useState<RecentAlert[]>([])

  // Historie beim Laden wiederherstellen (Overlay wurde neu geladen).
  useEffect(() => {
    if (isDemo) return
    fetch('/api/state')
      .then((r) => r.json())
      .then((s: { recentAlerts?: RecentAlert[] }) => {
        if (s.recentAlerts?.length) setItems(s.recentAlerts.slice(-max).reverse())
      })
      .catch(() => {})
  }, [max])

  useEventStream((ev) => {
    if (ev.kind !== 'alert') return
    const a = ev.payload as Alert
    setItems((prev) => [{ ...a, time: ev.time }, ...prev].slice(0, max))
  })

  return (
    <div className="events">
      <div className="eyebrow events__title">{param('label', 'Letzte Ereignisse')}</div>
      {items.length === 0 && <div className="card events__item events__empty">Noch nichts passiert …</div>}
      {items.map((a) => {
        const info = alertInfo(a)
        return (
          <div className="card events__item" key={`${a.time}-${a.user}-${a.type}`} style={{ ['--alert-color' as string]: info.color }}>
            <span className="events__icon">{info.icon}</span>
            <span className="events__text">
              <strong>{a.user}</strong> {info.verb}
            </span>
          </div>
        )
      })}
    </div>
  )
}
