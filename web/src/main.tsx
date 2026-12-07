import React from 'react'
import { createRoot } from 'react-dom/client'
import { DeathCounter } from './widgets/DeathCounter'
import { StatsWidget } from './widgets/StatsWidget'
import { FollowerWidget } from './widgets/FollowerWidget'
import { GoalWidget } from './widgets/GoalWidget'
import { ChatWidget } from './widgets/ChatWidget'
import { AlertWidget } from './widgets/AlertWidget'
import { EventsWidget } from './widgets/EventsWidget'
import { CritterWorld } from './widgets/CritterWorld'
import { applyTheme, isDemo } from './config'
import './styles.css'

applyTheme()
if (isDemo) document.documentElement.dataset.demo = ''

const OVERLAYS = [
  { path: '/overlay/deaths', title: 'Todeszähler', text: 'Ziffernwalze, per !deaths + / - / reset steuerbar.', size: '420 × 120', el: <DeathCounter /> },
  { path: '/overlay/stats', title: 'Live-Status', text: 'Live-Punkt, Uptime und Zuschauer. show=uptime,viewers,game', size: '520 × 90', el: <StatsWidget /> },
  { path: '/overlay/follower', title: 'Neuester Follower', text: 'Zeigt den letzten Follower mit Einblend-Animation.', size: '480 × 120', el: <FollowerWidget /> },
  { path: '/overlay/goal', title: 'Follower-Ziel', text: 'Fortschrittsbalken. goal=500&label=Ziel', size: '520 × 120', el: <GoalWidget /> },
  { path: '/overlay/alerts', title: 'Alerts', text: 'Follow, Sub, Cheer, Raid, Kanalpunkte mit Queue und Sound. duration, sound=0, volume, types, minbits', size: '800 × 300', el: <AlertWidget /> },
  { path: '/overlay/events', title: 'Event-Ticker', text: 'Die letzten Ereignisse als Liste. max=5', size: '420 × 400', el: <EventsWidget /> },
  { path: '/overlay/chat', title: 'Chat', text: 'Chat mit Emotes. max, ttl, commands=1, hide=name', size: '480 × 700', el: <ChatWidget /> },
  { path: '/overlay/critters', title: 'Critter-Welt', text: 'Ein Wesen pro Chatter mit Sprechblase. Reagiert auf !hype und Follows.', size: '1920 × 1080', el: <CritterWorld /> },
]

/**
 * Overlays werden per Pfad gewählt, damit jedes als eigene Browserquelle in OBS
 * laufen kann (z. B. http://localhost:8080/overlay/deaths). Ein einfacher Switch
 * genügt – ein Router wäre für eine Handvoll Seiten Overkill.
 */
function Overlay() {
  const hit = OVERLAYS.find((o) => o.path === window.location.pathname)
  if (hit) return hit.el

  return (
    <div className="overlay-index">
      <h1>Stream-Overlays</h1>
      <p>
        Jede Seite ist eine eigene OBS-Browserquelle mit transparentem Hintergrund. Hänge <code>?demo=1</code> an,
        um sie mit Fake-Daten zu testen, ohne live zu sein.
      </p>
      <p>
        Gemeinsame Parameter: <code>theme=dark|light|neon|minimal</code> <code>accent=%23ff3d81</code>{' '}
        <code>scale=1.5</code>
      </p>
      <div className="index-grid">
        {OVERLAYS.map((o) => (
          <div className="index-tile" key={o.path}>
            <h2>{o.title}</h2>
            <p>{o.text}</p>
            <p>
              Empfohlene Größe: <code>{o.size}</code>
            </p>
            <div className="index-tile__links">
              <a href={o.path}>Live</a>
              <a href={`${o.path}?demo=1`}>Demo</a>
              <a href={`${o.path}?demo=1&theme=neon`}>Neon-Demo</a>
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}

createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <Overlay />
  </React.StrictMode>,
)
