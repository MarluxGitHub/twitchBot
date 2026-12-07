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
import { Dashboard } from './dashboard/Dashboard'
import { OverlayGate } from './visibility'
import { OVERLAYS } from './overlayMeta'
import { applyTheme, isDemo } from './config'
import './styles.css'

applyTheme()
if (isDemo) document.documentElement.dataset.demo = ''

const ELEMENTS: Record<string, JSX.Element> = {
  '/overlay/deaths': <DeathCounter />,
  '/overlay/stats': <StatsWidget />,
  '/overlay/follower': <FollowerWidget />,
  '/overlay/goal': <GoalWidget />,
  '/overlay/alerts': <AlertWidget />,
  '/overlay/events': <EventsWidget />,
  '/overlay/chat': <ChatWidget />,
  '/overlay/critters': <CritterWorld />,
}

/**
 * Overlays werden per Pfad gewählt, damit jedes als eigene Browserquelle in OBS
 * laufen kann (z. B. http://localhost:8080/overlay/deaths). Ein einfacher Switch
 * genügt – ein Router wäre für eine Handvoll Seiten Overkill.
 */
function Overlay() {
  const path = window.location.pathname.replace(/\/+$/, '')
  if (path === '/dashboard') return <Dashboard />
  if (ELEMENTS[path]) return <OverlayGate name={path.replace('/overlay/', '')}>{ELEMENTS[path]}</OverlayGate>

  return (
    <div className="overlay-index">
      <h1>Stream-Overlays</h1>
      <p>
        <a href="/dashboard">→ Zum Dashboard</a> (Befehle, Zähler, Test-Alerts, URL-Generator)
      </p>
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
