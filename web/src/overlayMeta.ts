/** Metadaten der Overlays – von der Übersichtsseite und dem Dashboard gemeinsam genutzt. */
export interface OverlayMeta {
  path: string
  title: string
  text: string
  /** Empfohlene Größe der OBS-Browserquelle. */
  size: string
  /** Beispiel für overlay-spezifische Parameter. */
  extra: string
}

export const OVERLAYS: OverlayMeta[] = [
  { path: '/overlay/deaths', title: 'Todeszähler', text: 'Ziffernwalze, per !deaths + / - / reset steuerbar.', size: '420 × 120', extra: 'label=Tode' },
  { path: '/overlay/stats', title: 'Live-Status', text: 'Live-Punkt, Uptime und Zuschauer.', size: '520 × 90', extra: 'show=uptime,viewers,game' },
  { path: '/overlay/follower', title: 'Neuester Follower', text: 'Zeigt den letzten Follower mit Einblend-Animation.', size: '480 × 120', extra: 'label=Neuester Follower' },
  { path: '/overlay/goal', title: 'Follower-Ziel', text: 'Fortschrittsbalken zum nächsten Ziel.', size: '520 × 120', extra: 'goal=500&label=Follower-Ziel' },
  { path: '/overlay/alerts', title: 'Alerts', text: 'Follow, Sub, Cheer, Raid und Kanalpunkte mit Queue und Sound.', size: '800 × 300', extra: 'duration=6&volume=0.35&types=follow,sub,cheer' },
  { path: '/overlay/events', title: 'Event-Ticker', text: 'Die letzten Ereignisse als Liste.', size: '420 × 400', extra: 'max=5' },
  { path: '/overlay/chat', title: 'Chat', text: 'Chat mit Emotes und Rollen-Akzenten.', size: '480 × 700', extra: 'max=8&ttl=45&hide=nightbot' },
  { path: '/overlay/critters', title: 'Katzen-Welt', text: 'Eine Katze pro Chatter mit Sprechblase. Reagiert auf !hype, Follows und Alerts.', size: '1920 × 1080', extra: 'max=40' },
]
