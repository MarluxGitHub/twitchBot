import { useEffect, useRef } from 'react'
import type { BusEvent } from './useOverlayState'

/**
 * useEventStream opens the overlay WebSocket and invokes onEvent for every event
 * as it arrives (reconnecting with exponential backoff). Unlike useOverlayState
 * — which collapses events into latest state — this exposes the raw stream, for
 * overlays that react to each event (e.g. the Critter World).
 */
export function useEventStream(onEvent: (ev: BusEvent) => void) {
  const handlerRef = useRef(onEvent)
  handlerRef.current = onEvent

  useEffect(() => {
    let closed = false
    let ws: WebSocket | null = null
    let retry = 0
    let timer: number | undefined

    function connect() {
      const proto = location.protocol === 'https:' ? 'wss' : 'ws'
      ws = new WebSocket(`${proto}://${location.host}/ws`)
      ws.onopen = () => {
        retry = 0
      }
      ws.onmessage = (e) => {
        try {
          handlerRef.current(JSON.parse(e.data as string) as BusEvent)
        } catch {
          // Ignore malformed frames.
        }
      }
      ws.onclose = () => {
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
  }, [])
}
