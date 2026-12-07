import type { BusEvent } from './types'
import { isDemo } from './config'
import { startDemo } from './demo'

/**
 * Gemeinsame Verbindung zum Bot: ein WebSocket mit Reconnect (exponentielles
 * Backoff). Im Demo-Modus liefert stattdessen der Demo-Generator die Events.
 *
 * Gibt eine Funktion zum Beenden zurück. onOpen wird bei jedem (Re-)Connect
 * aufgerufen – dort holen Widgets ihren Snapshot nach, weil der Bus nur
 * Best-Effort-Deltas liefert.
 */
export function openStream(onEvent: (ev: BusEvent) => void, onOpen?: () => void, onClose?: () => void): () => void {
  if (isDemo) {
    onOpen?.()
    return startDemo(onEvent)
  }

  let closed = false
  let ws: WebSocket | null = null
  let retry = 0
  let timer: number | undefined

  function connect() {
    const proto = location.protocol === 'https:' ? 'wss' : 'ws'
    ws = new WebSocket(`${proto}://${location.host}/ws`)
    ws.onopen = () => {
      retry = 0
      onOpen?.()
    }
    ws.onmessage = (e) => {
      try {
        onEvent(JSON.parse(e.data as string) as BusEvent)
      } catch {
        // Fehlerhafte Frames ignorieren.
      }
    }
    ws.onclose = () => {
      onClose?.()
      if (closed) return
      const delay = Math.min(1000 * 2 ** retry, 15000)
      retry++
      timer = window.setTimeout(connect, delay)
    }
    ws.onerror = () => ws?.close()
  }

  connect()
  return () => {
    closed = true
    window.clearTimeout(timer)
    ws?.close()
  }
}
