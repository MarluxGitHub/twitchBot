import { useOverlayState } from '../useOverlayState'
import { HeartIcon } from '../components/icons'
import { param } from '../config'

/** Neuester Follower. Parameter: label (Standard „Neuester Follower“). */
export function FollowerWidget() {
  const { follower } = useOverlayState()
  return (
    <div className="card follower">
      <span className="badge badge--accent">
        <HeartIcon />
      </span>
      <span className="follower__text">
        <span className="eyebrow">{param('label', 'Neuester Follower')}</span>
        {/* key startet die Einblend-Animation bei jedem neuen Follower. */}
        <span key={follower?.name ?? '-'} className="follower__name">
          {follower?.name ?? '—'}
        </span>
      </span>
    </div>
  )
}
