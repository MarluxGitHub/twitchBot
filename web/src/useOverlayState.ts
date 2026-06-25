import { useEffect, useState } from 'react'

export interface BusEvent {
  kind: string
  payload: unknown
  time: string
}

interface StateResponse {
  counters: Record<string, number>
}

interface DeathCounterChanged {
  channel: string
  name: string
  count: number
}

/**
 * useOverlayState hydrates widget state from /api/state, then keeps it live over
 * the WebSocket. It reconnects with exponential backoff and re-hydrates on every
 * (re)connect, so the overlay self-heals after OBS scene switches or bot
 * restarts — even though the bus delivers best-effort deltas that may be dropped.
 */
export function useOverlayState() {
  const [counters, setCounters] = useState<Record<string, number>>({})
  const [connected, setConnected] = useState(false)

  useEffect(() => {
    let closed = false
    let ws: WebSocket | null = null
    let retry = 0
    let reconnectTimer: number | undefined

    async function hydrate() {
      try {
        const res = await fetch('/api/state')
        if (!res.ok) return
        const data = (await res.json()) as StateResponse
        setCounters(data.counters ?? {})
      } catch {
        // Ignore — the socket reconnect loop will hydrate again on success.
      }
    }

    function apply(ev: BusEvent) {
      if (ev.kind === 'death.counter.changed') {
        const p = ev.payload as DeathCounterChanged
        setCounters((prev) => ({ ...prev, [p.name]: p.count }))
      }
    }

    function connect() {
      void hydrate()
      const proto = location.protocol === 'https:' ? 'wss' : 'ws'
      ws = new WebSocket(`${proto}://${location.host}/ws`)
      ws.onopen = () => {
        retry = 0
        setConnected(true)
      }
      ws.onmessage = (e) => {
        try {
          apply(JSON.parse(e.data as string) as BusEvent)
        } catch {
          // Ignore malformed frames.
        }
      }
      ws.onclose = () => {
        setConnected(false)
        if (closed) return
        const delay = Math.min(1000 * 2 ** retry, 15000)
        retry++
        reconnectTimer = window.setTimeout(connect, delay)
      }
      ws.onerror = () => ws?.close()
    }

    connect()
    return () => {
      closed = true
      window.clearTimeout(reconnectTimer)
      ws?.close()
    }
  }, [])

  return { counters, connected }
}
