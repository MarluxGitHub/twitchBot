import { useEffect, useRef, useState } from 'react'
import { useOverlayState } from '../useOverlayState'
import { AnimatedNumber } from '../components/AnimatedNumber'
import { SkullIcon } from '../components/icons'
import { param } from '../config'

/**
 * Todeszähler. Parameter: label (Standard „Tode“), counter (Zähler-Name, Standard „deaths“).
 * Beim Wertwechsel rollt die Ziffernwalze und die Karte blitzt kurz auf.
 */
export function DeathCounter() {
  const { counters } = useOverlayState()
  const count = counters[param('counter', 'deaths')] ?? 0
  const label = param('label', 'Tode')

  const [flash, setFlash] = useState(false)
  const prev = useRef(count)
  useEffect(() => {
    if (prev.current === count) return
    prev.current = count
    setFlash(true)
    const t = window.setTimeout(() => setFlash(false), 700)
    return () => window.clearTimeout(t)
  }, [count])

  return (
    <div className={`card death${flash ? ' is-flash' : ''}`}>
      <span className="badge badge--danger">
        <SkullIcon />
      </span>
      <span className="death__text">
        <span className="eyebrow">{label}</span>
        <span className="death__value">
          <AnimatedNumber value={count} />
        </span>
      </span>
    </div>
  )
}
