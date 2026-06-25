import { useOverlayState } from '../useOverlayState'

/** FollowerWidget shows the channel's most recent follower. */
export function FollowerWidget() {
  const { follower } = useOverlayState()
  return (
    <div className="follower">
      <span className="follower__heart">💜</span>
      <span className="follower__text">
        <span className="follower__label">Latest Follower</span>
        <span className="follower__name">{follower?.name ?? '—'}</span>
      </span>
    </div>
  )
}
