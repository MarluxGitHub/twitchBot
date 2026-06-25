import React from 'react'
import { createRoot } from 'react-dom/client'
import { DeathCounter } from './widgets/DeathCounter'
import { StatsWidget } from './widgets/StatsWidget'
import { FollowerWidget } from './widgets/FollowerWidget'
import { CritterWorld } from './widgets/CritterWorld'
import './styles.css'

/**
 * Overlays are selected by path so each can be added to OBS as its own browser
 * source (e.g. http://localhost:8080/overlay/deaths). Routing is a plain switch
 * to avoid pulling in a router dependency for a handful of pages.
 */
function Overlay() {
  switch (window.location.pathname) {
    case '/overlay/deaths':
      return <DeathCounter />
    case '/overlay/stats':
      return <StatsWidget />
    case '/overlay/follower':
      return <FollowerWidget />
    case '/overlay/critters':
      return <CritterWorld />
    default:
      return (
        <div className="overlay-index">
          <h1>Stream Overlays</h1>
          <ul>
            <li>
              <a href="/overlay/deaths">/overlay/deaths</a> — Death counter
            </li>
            <li>
              <a href="/overlay/stats">/overlay/stats</a> — Uptime &amp; viewers
            </li>
            <li>
              <a href="/overlay/follower">/overlay/follower</a> — Latest follower
            </li>
            <li>
              <a href="/overlay/critters">/overlay/critters</a> — Chat Critter World
            </li>
          </ul>
        </div>
      )
  }
}

createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <Overlay />
  </React.StrictMode>,
)
