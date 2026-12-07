import { useEffect, useState } from 'react'
import { openStream } from './stream'
import { isDemo } from './config'
import { demoCounters, demoFollower, demoStream } from './demo'
import type { BusEvent, LatestFollower, StreamStats } from './types'

export type { BusEvent, LatestFollower, StreamStats }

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
 * useOverlayState hydriert den Widget-Zustand aus /api/state und hält ihn danach
 * per WebSocket aktuell. Bei jedem (Re-)Connect wird neu hydriert, sodass sich
 * Overlays nach OBS-Szenenwechseln oder Bot-Neustarts selbst heilen.
 */
export function useOverlayState(): OverlayState {
  const [counters, setCounters] = useState<Record<string, number>>(isDemo ? demoCounters : {})
  const [stream, setStream] = useState<StreamStats | null>(isDemo ? demoStream() : null)
  const [follower, setFollower] = useState<LatestFollower | null>(isDemo ? demoFollower : null)
  const [connected, setConnected] = useState(isDemo)

  useEffect(() => {
    async function hydrate() {
      if (isDemo) return
      try {
        const res = await fetch('/api/state')
        if (!res.ok) return
        const data = (await res.json()) as StateResponse
        setCounters(data.counters ?? {})
        if (data.stream) setStream(data.stream)
        if (data.latestFollower) setFollower(data.latestFollower)
      } catch {
        // Ignorieren – der nächste Reconnect hydriert erneut.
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

    return openStream(
      apply,
      () => {
        setConnected(true)
        void hydrate()
      },
      () => setConnected(false),
    )
  }, [])

  return { counters, stream, follower, connected }
}
