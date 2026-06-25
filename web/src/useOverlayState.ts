import { useEffect, useState } from 'react'

export interface BusEvent {
  kind: string
  payload: unknown
  time: string
}

export interface StreamStats {
  live: boolean
  viewers: number
  startedAt: string
  title: string
  game: string
}

export interface LatestFollower {
  name: string
  total: number
}

interface StateResponse {
  counters: Record<string, number>
  stream?: StreamStats | null
  latestFollower?: LatestFollower | null
}

interface DeathCounterChanged {
  channel: string
  name: string
  count: number
}

export interface OverlayState {
  counters: Record<string, number>
  stream: StreamStats | null
  follower: LatestFollower | null
  connected: boolean
}

/**
 * useOverlayState hydrates widget state from /api/state, then keeps it live over
 * the WebSocket. It reconnects with exponential backoff and re-hydrates on every
 * (re)connect, so overlays self-heal after OBS scene switches or bot restarts —
 * the bus delivers best-effort deltas that the snapshot reconciles.
 */
export function useOverlayState(): OverlayState {
  const [counters, setCounters] = useState<Record<string, number>>({})
  const [stream, setStream] = useState<StreamStats | null>(null)
  const [follower, setFollower] = useState<LatestFollower | null>(null)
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
        if (data.stream) setStream(data.stream)
        if (data.latestFollower) setFollower(data.latestFollower)
      } catch {
        // Ignore — the socket reconnect loop will hydrate again on success.
      }
    }

    function apply(ev: BusEvent) {
      switch (ev.kind) {
        case 'death.counter.changed': {
          const p = ev.payload as DeathCounterChanged
          setCounters((prev) => ({ ...prev, [p.name]: p.count }))
          break
        }
        case 'stream.stats':
          setStream(ev.payload as StreamStats)
          break
        case 'latest.follower':
          setFollower(ev.payload as LatestFollower)
          break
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

  return { counters, stream, follower, connected }
}
