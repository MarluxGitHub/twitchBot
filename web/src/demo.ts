import type { BusEvent, StreamStats, LatestFollower } from './types'

/**
 * Demo-Modus (?demo=1): erzeugt plausible Fake-Daten, damit man Overlays in OBS
 * positionieren und Themes testen kann, ohne live zu sein.
 */

export const demoStream = (): StreamStats => ({
  live: true,
  viewers: 128,
  startedAt: new Date(Date.now() - (1 * 3600 + 23 * 60) * 1000).toISOString(),
  title: 'Demo-Stream',
  game: 'Elden Ring',
})

export const demoFollower: LatestFollower = { name: 'NeueZuschauerin', total: 482 }
export const demoCounters = { deaths: 17 }

const USERS = [
  { user: 'Luna', role: 'moderator', color: '#ff6fb5' },
  { user: 'Kevin_42', role: 'subscriber', color: '#4fc3f7' },
  { user: 'PixelPete', role: '', color: '#9ccc65' },
  { user: 'DerDrache', role: 'vip', color: '#ffb74d' },
  { user: 'Mira', role: 'subscriber', color: '#ba68c8' },
  { user: 'Tobi', role: '', color: '#e57373' },
]
const LINES = [
  'Hallo zusammen! 👋',
  'Der Boss ist doch easy',
  'GG, das war knapp!',
  'Welches Build spielst du?',
  'Haha, der Tod Nummer 17 😂',
  'Ich bin gleich wieder da, Pizza holen',
  'Mega Stream heute 💜',
  'Das Intro war richtig stark',
]

export function startDemo(onEvent: (ev: BusEvent) => void): () => void {
  const emit = (kind: string, payload: unknown) =>
    onEvent({ kind, payload, time: new Date().toISOString() })

  let n = 0
  let deaths = demoCounters.deaths
  let viewers = 128

  const chat = window.setInterval(() => {
    const u = USERS[n % USERS.length]
    const text = LINES[(n * 3) % LINES.length]
    n++
    emit('chat.activity', { user: u.user, role: u.role })
    emit('chat.message', { id: `demo-${n}`, user: u.user, role: u.role, color: u.color, text })
  }, 2200)

  const misc = window.setInterval(() => {
    deaths++
    emit('death.counter.changed', { channel: 'demo', name: 'deaths', count: deaths })
  }, 9000)

  const stats = window.setInterval(() => {
    viewers = Math.max(20, viewers + Math.round((Math.random() - 0.4) * 8))
    emit('stream.stats', { ...demoStream(), viewers })
  }, 6000)

  const hype = window.setInterval(() => emit('hype', { by: 'Luna' }), 17000)
  const follow = window.setInterval(() => {
    emit('latest.follower', { name: `Neu_${(n % 90) + 10}`, total: 483 + n })
  }, 23000)

  const ALERTS = [
    { type: 'follow', user: 'NeueZuschauerin' },
    { type: 'sub', user: 'Kevin_42', tier: '1' },
    { type: 'cheer', user: 'PixelPete', amount: 500, message: 'Cheer500 weiter so!' },
    { type: 'resub', user: 'Mira', amount: 14, tier: '2', message: 'Schon über ein Jahr dabei 💜' },
    { type: 'giftsub', user: 'DerDrache', amount: 5, tier: '1' },
    { type: 'raid', user: 'GrosserStreamer', amount: 42 },
    { type: 'redeem', user: 'Tobi', reward: 'Trink einen Schluck Wasser' },
  ]
  let a = 0
  const alertTimer = window.setInterval(() => emit('alert', ALERTS[a++ % ALERTS.length]), 9000)
  const firstAlert = window.setTimeout(() => emit('alert', ALERTS[a++ % ALERTS.length]), 1500)

  // Erste Chatter sofort sichtbar machen.
  USERS.slice(0, 4).forEach((u) => emit('chat.activity', { user: u.user, role: u.role }))

  return () => {
    ;[chat, misc, stats, hype, follow, alertTimer].forEach((id) => window.clearInterval(id))
    window.clearTimeout(firstAlert)
  }
}
