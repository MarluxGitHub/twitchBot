import { useEffect, useRef, useState } from 'react'
import { useOverlayState } from '../useOverlayState'

/** DeathCounter renders the live death count, popping briefly when it changes. */
export function DeathCounter() {
  const { counters } = useOverlayState()
  const count = counters['deaths'] ?? 0

  const [pulse, setPulse] = useState(false)
  const prev = useRef(count)
  useEffect(() => {
    if (prev.current !== count) {
      prev.current = count
      setPulse(true)
      const t = window.setTimeout(() => setPulse(false), 350)
      return () => window.clearTimeout(t)
    }
  }, [count])

  return (
    <div className="death-counter">
      <span className="death-counter__skull">💀</span>
      <span className="death-counter__label">Deaths</span>
      <span className={`death-counter__value${pulse ? ' is-pulse' : ''}`}>{count}</span>
    </div>
  )
}
