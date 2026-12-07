import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { openStream } from './stream'
import { isDemo } from './config'

/**
 * Overlays lassen sich per Chat (!overlay) oder Dashboard ein- und ausblenden. Der
 * Zustand liegt im Bot: /api/state nennt die ausgeblendeten Namen, das Event
 * overlay.visibility meldet Änderungen live.
 */
const VisibleContext = createContext(true)

/** useOverlayVisible sagt einem Widget, ob es gerade eingeblendet ist. */
export const useOverlayVisible = () => useContext(VisibleContext)

interface VisibilityPayload {
  name: string
  visible: boolean
}

/** useHiddenOverlays liefert die Menge ausgeblendeter Overlays; ready ist true, sobald der erste Abruf lief. */
export function useHiddenOverlays(): { hidden: Set<string>; ready: boolean } {
  const [hidden, setHidden] = useState<Set<string>>(new Set())
  const [ready, setReady] = useState(isDemo)

  useEffect(() => {
    // Zählt eingetroffene Events. Läuft eines ein, während der Snapshot noch
    // unterwegs ist, wäre dessen Antwort veraltet – dann wird neu abgerufen.
    let eventSeq = 0

    async function hydrate(attempt = 0) {
      if (isDemo) return
      const seq = eventSeq
      try {
        const res = await fetch('/api/state')
        if (res.ok) {
          const data = (await res.json()) as { hiddenOverlays?: string[] }
          if (seq !== eventSeq && attempt < 2) return hydrate(attempt + 1)
          setHidden(new Set(data.hiddenOverlays ?? []))
        }
      } catch {
        // Bot nicht erreichbar: sichtbar lassen.
      }
      setReady(true)
    }
    return openStream(
      (ev) => {
        if (ev.kind !== 'overlay.visibility') return
        eventSeq++
        const p = ev.payload as VisibilityPayload
        setHidden((prev) => {
          const next = new Set(prev)
          if (p.visible) next.delete(p.name)
          else next.add(p.name)
          return next
        })
      },
      () => void hydrate(),
    )
  }, [])

  return { hidden, ready }
}

/**
 * OverlayGate blendet sein Overlay weich aus/ein. Es bleibt eingehängt (Chat-Verlauf,
 * Katzen usw. bleiben erhalten); nur Alerts schweigen im ausgeblendeten Zustand.
 * Bis der Zustand bekannt ist, bleibt das Overlay unsichtbar – so blitzt ein
 * ausgeblendetes Overlay beim Laden der OBS-Quelle nicht kurz auf.
 */
export function OverlayGate({ name, children }: { name: string; children: ReactNode }) {
  const { hidden, ready } = useHiddenOverlays()
  const visible = ready && !hidden.has(name)
  return (
    <VisibleContext.Provider value={visible}>
      <div className={`gate${visible ? '' : ' is-hidden'}`}>{children}</div>
    </VisibleContext.Provider>
  )
}

/** Für Widgets, die in Event-Handlern den aktuellen Zustand brauchen. */
export function useVisibleRef() {
  const visible = useOverlayVisible()
  const ref = useRef(visible)
  ref.current = visible
  return ref
}
