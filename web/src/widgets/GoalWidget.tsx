import { useOverlayState } from '../useOverlayState'
import { numParam, param } from '../config'

/** Nächste „runde“ Zielmarke oberhalb von n (50, 100, 250, 500, 1000, …). */
function autoGoal(n: number): number {
  const steps = [50, 100, 250, 500, 1000, 2500, 5000, 10000, 25000, 50000]
  return steps.find((s) => s > n) ?? Math.ceil((n + 1) / 10000) * 10000
}

/**
 * Follower-Ziel als Fortschrittsbalken.
 * Parameter: goal (Zielwert, Standard automatisch), label (Standard „Follower-Ziel“),
 *            start (Offset, falls der Zähler nicht bei 0 beginnen soll).
 */
export function GoalWidget() {
  const { follower } = useOverlayState()
  const current = Math.max(0, (follower?.total ?? 0) - numParam('start', 0))
  const goal = numParam('goal', 0) || autoGoal(current)
  const pct = Math.min(100, Math.round((current / goal) * 100))

  return (
    <div className="card goal">
      <div className="goal__head">
        <span className="eyebrow">{param('label', 'Follower-Ziel')}</span>
        <span className="goal__count">
          <span className="num">{current.toLocaleString('de-DE')}</span>
          <span className="goal__sep"> / </span>
          <span className="num">{goal.toLocaleString('de-DE')}</span>
        </span>
      </div>
      <div className="bar" role="progressbar" aria-valuemin={0} aria-valuemax={goal} aria-valuenow={current}>
        <div className="bar__fill" style={{ width: `${pct}%` }} />
        <span className="bar__pct">{pct}%</span>
      </div>
    </div>
  )
}
