import { useEffect, useRef } from 'react'
import { openStream } from './stream'
import type { BusEvent } from './types'

export type { BusEvent }

/**
 * useEventStream ruft onEvent für jedes Event auf, sobald es eintrifft. Anders
 * als useOverlayState (letzter Zustand) liefert es den rohen Strom – für
 * Overlays, die auf jedes Ereignis reagieren (Chat, Critter, Alerts).
 */
export function useEventStream(onEvent: (ev: BusEvent) => void) {
  const handlerRef = useRef(onEvent)
  handlerRef.current = onEvent

  useEffect(() => openStream((ev) => handlerRef.current(ev)), [])
}
