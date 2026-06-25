import { useEffect, useRef, useState } from 'react'
import { useEventStream } from '../useEventStream'

// RPG-flavoured avatars; a chatter is mapped to one deterministically by name.
const CRITTERS = ['🧙', '🧝', '🧚', '🦸', '🏹', '🗡️', '🛡️', '🐉', '🐲', '🦄', '🐺', '🧌', '👹', '🧞', '🦊', '🐾']

const IDLE_MS = 4 * 60 * 1000 // despawn a chatter after this much silence
const MAX_CRITTERS = 40
const GROUND_TOP = 0.62 // critters roam between 62% and 90% of the viewport height
const GROUND_BOTTOM = 0.9

interface Critter {
  user: string
  role: string
  kind: string
  hue: number
  x: number
  y: number
  vx: number
  bob: number
  lastSeen: number
  jumpUntil: number
  celebrateUntil: number
}

// hash maps a username to a stable non-negative integer (so the same chatter
// always gets the same avatar and colour).
function hash(s: string): number {
  let h = 2166136261
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i)
    h = Math.imul(h, 16777619)
  }
  return h >>> 0
}

/** CritterWorld renders a live avatar per active chatter wandering the screen. */
export function CritterWorld() {
  const critters = useRef<Map<string, Critter>>(new Map())
  const nodes = useRef<Map<string, HTMLDivElement>>(new Map())
  const view = useRef({ w: window.innerWidth, h: window.innerHeight })
  // Bumped only when the SET of critters changes (spawn/despawn); per-frame
  // motion is applied directly to DOM nodes to avoid re-rendering React.
  const [, setVersion] = useState(0)

  useEffect(() => {
    const onResize = () => {
      view.current = { w: window.innerWidth, h: window.innerHeight }
    }
    window.addEventListener('resize', onResize)
    return () => window.removeEventListener('resize', onResize)
  }, [])

  function spawnOrTouch(user: string, role: string, now: number): Critter {
    const existing = critters.current.get(user)
    if (existing) {
      existing.lastSeen = now
      if (role) existing.role = role
      return existing
    }
    const h = hash(user)
    const { w, h: vh } = view.current
    const critter: Critter = {
      user,
      role,
      kind: role === 'broadcaster' ? '👑' : CRITTERS[h % CRITTERS.length],
      hue: h % 360,
      x: 40 + Math.random() * Math.max(1, w - 80),
      y: vh * (GROUND_TOP + Math.random() * (GROUND_BOTTOM - GROUND_TOP)),
      vx: (Math.random() < 0.5 ? -1 : 1) * (18 + Math.random() * 26),
      bob: Math.random() * Math.PI * 2,
      lastSeen: now,
      jumpUntil: 0,
      celebrateUntil: 0,
    }
    critters.current.set(user, critter)

    // Keep only the most recently active critters.
    if (critters.current.size > MAX_CRITTERS) {
      let oldest: string | null = null
      let oldestSeen = Infinity
      critters.current.forEach((c, u) => {
        if (c.lastSeen < oldestSeen) {
          oldestSeen = c.lastSeen
          oldest = u
        }
      })
      if (oldest) {
        critters.current.delete(oldest)
        nodes.current.delete(oldest)
      }
    }

    setVersion((v) => v + 1)
    return critter
  }

  useEventStream((ev) => {
    const now = performance.now()
    if (ev.kind === 'chat.activity') {
      const p = ev.payload as { user: string; role: string }
      if (p.user) spawnOrTouch(p.user, p.role, now)
    } else if (ev.kind === 'hype') {
      critters.current.forEach((c) => {
        c.jumpUntil = now + 1100
      })
    } else if (ev.kind === 'latest.follower') {
      const p = ev.payload as { name: string }
      if (p.name) {
        const c = spawnOrTouch(p.name, '', now)
        c.celebrateUntil = now + 4500
        c.jumpUntil = now + 1100
      }
    }
  })

  // Animation loop: move critters and apply transforms directly to the DOM.
  useEffect(() => {
    let raf = 0
    let prev = performance.now()
    const tick = (now: number) => {
      const dt = Math.min(0.05, (now - prev) / 1000)
      prev = now
      const { w } = view.current

      const remove: string[] = []
      critters.current.forEach((c, user) => {
        if (now - c.lastSeen > IDLE_MS) {
          remove.push(user)
          return
        }
        c.x += c.vx * dt
        const margin = 36
        if (c.x < margin) {
          c.x = margin
          c.vx = Math.abs(c.vx)
        } else if (c.x > w - margin) {
          c.x = w - margin
          c.vx = -Math.abs(c.vx)
        }
        c.bob += dt * 3
        const bobY = Math.sin(c.bob) * 4
        const jump = now < c.jumpUntil ? Math.abs(Math.sin(((c.jumpUntil - now) / 1000) * Math.PI * 3)) * 26 : 0

        const node = nodes.current.get(user)
        if (node) {
          node.style.transform = `translate(${c.x}px, ${c.y - bobY - jump}px)`
          node.style.setProperty('--dir', c.vx < 0 ? '-1' : '1')
          node.classList.toggle('critter--celebrate', now < c.celebrateUntil)
        }
      })

      if (remove.length) {
        remove.forEach((u) => {
          critters.current.delete(u)
          nodes.current.delete(u)
        })
        setVersion((v) => v + 1)
      }
      raf = requestAnimationFrame(tick)
    }
    raf = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(raf)
  }, [])

  return (
    <div className="critter-world">
      {Array.from(critters.current.values()).map((c) => (
        <div
          key={c.user}
          className={`critter critter--${c.role || 'viewer'}`}
          ref={(el) => {
            if (el) nodes.current.set(c.user, el)
            else nodes.current.delete(c.user)
          }}
          style={{ ['--hue' as string]: String(c.hue) }}
        >
          <div className="critter__in">
            <div className="critter__flip">
              <div className="critter__body">{c.kind}</div>
            </div>
            <div className="critter__name">{c.user}</div>
            <div className="critter__spark">✨ new follow!</div>
          </div>
        </div>
      ))}
    </div>
  )
}
