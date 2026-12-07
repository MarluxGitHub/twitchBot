import { useEffect, useRef, useState } from 'react'
import { useEventStream } from '../useEventStream'
import { numParam, param } from '../config'
import { alertInfo, ALERT_TYPES } from '../alertInfo'
import { playAlertSound } from '../sound'
import { useVisibleRef } from '../visibility'
import type { Alert } from '../types'

/**
 * Alert-Overlay: zeigt Follows, Subs, Cheers, Raids und Kanalpunkte nacheinander
 * (Warteschlange), mit Animation und Klang.
 * Parameter: duration (Sekunden, Standard 6), sound (0 = stumm), volume (0–1, Standard 0.35),
 *            types=follow,sub,… (nur diese anzeigen), minbits (Mindest-Bits für Cheers).
 */
export function AlertWidget() {
  const duration = Math.max(2, numParam('duration', 6)) * 1000
  const volume = param('sound') === '0' ? 0 : numParam('volume', 0.35)
  const allowed = new Set(param('types') ? param('types').split(',') : ALERT_TYPES)
  const minBits = numParam('minbits', 0)

  const [current, setCurrent] = useState<Alert | null>(null)
  const [leaving, setLeaving] = useState(false)
  const [version, setVersion] = useState(0) // weckt den Dequeue-Effekt bei neuen Alerts
  const queue = useRef<Alert[]>([])
  const visibleRef = useVisibleRef()

  useEventStream((ev) => {
    if (ev.kind !== 'alert') return
    // Ausgeblendet: Alerts verwerfen, statt sie später gesammelt abzuspielen.
    if (!visibleRef.current) return
    const a = ev.payload as Alert
    if (!allowed.has(a.type)) return
    if (a.type === 'cheer' && (a.amount ?? 0) < minBits) return
    queue.current.push(a)
    setVersion((v) => v + 1)
  })

  // Nächsten Alert holen, sobald nichts angezeigt wird.
  useEffect(() => {
    if (current || queue.current.length === 0) return
    const t = window.setTimeout(() => {
      setLeaving(false)
      setCurrent(queue.current.shift() ?? null)
    }, 400)
    return () => window.clearTimeout(t)
  }, [current, version])

  // Anzeigedauer und Ausblenden eines laufenden Alerts.
  useEffect(() => {
    if (!current) return
    playAlertSound(current.type, volume)
    const out = window.setTimeout(() => setLeaving(true), duration)
    const done = window.setTimeout(() => setCurrent(null), duration + 600)
    return () => {
      window.clearTimeout(out)
      window.clearTimeout(done)
    }
    // volume/duration ändern sich zur Laufzeit nicht (URL-Parameter).
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [current])

  if (!current) return null
  const info = alertInfo(current)

  return (
    <div className="alert-stage">
      <div
        className={`card alert${leaving ? ' is-leaving' : ''}`}
        style={{ ['--alert-color' as string]: info.color }}
        key={`${current.type}-${current.user}-${current.amount ?? 0}`}
      >
        <div className="alert__burst" aria-hidden>
          {Array.from({ length: 14 }, (_, i) => (
            <span key={i} style={{ ['--i' as string]: String(i) }} />
          ))}
        </div>
        <span className="alert__icon">{info.icon}</span>
        <span className="alert__text">
          <span className="alert__user">{current.user}</span>
          <span className="alert__verb">{info.verb}</span>
          {info.detail && <span className="alert__detail">{info.detail}</span>}
        </span>
        {current.test && <span className="alert__test">TEST</span>}
      </div>
    </div>
  )
}
