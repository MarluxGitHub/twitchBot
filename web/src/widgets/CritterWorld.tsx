import { useEffect, useRef, useState } from 'react'
import { useEventStream } from '../useEventStream'
import { numParam } from '../config'
import type { Alert, ChatMessage } from '../types'

const IDLE_MS = 4 * 60 * 1000 // Chatter nach so viel Stille despawnen
const FLOOR_OFFSET = 92 // Abstand der Katzen-Oberkante vom unteren Bildschirmrand (Sprite + Namensschild)
const LANE_DEPTH = 34 // Katzen laufen in einem schmalen Streifen, leicht versetzt für Tiefe
const BUBBLE_MS = 6000
const BUBBLE_MAX = 70

interface Critter {
  user: string
  role: string
  variant: number // 0 einfarbig, 1 getigert, 2 Socken, 3 Smoking
  fur: number // Index in FUR
  eye: number // Index in EYES
  hue: number // Farbe des Namensschilds
  x: number
  lane: number // 0..1 Tiefe im Laufstreifen (0 = ganz unten, vorne)
  vx: number
  bob: number
  speed: number
  pauseUntil: number // Katze sitzt bis zu diesem Zeitpunkt
  lastSeen: number
  jumpUntil: number
  celebrateUntil: number
  bubbleText: string
  bubbleUntil: number
  shownBubble: string
  sparkText: string // Text über der feiernden Katze
  shownSpark: string // zuletzt in den DOM geschriebener Text
}

// hash bildet einen Namen auf eine stabile Zahl ab (gleicher Chatter = gleiche Figur).
function hash(s: string): number {
  let h = 2166136261
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i)
    h = Math.imul(h, 16777619)
  }
  return h >>> 0
}

const clip = (s: string) => (s.length > BUBBLE_MAX ? s.slice(0, BUBBLE_MAX - 1) + '…' : s)

// Fellfarben: Grundton, dunkler Ton (Konturen/Streifen), heller Ton (Bauch/Ohr innen).
const FUR = [
  { base: '#f2a24d', dark: '#a85a17', light: '#ffd9a8' }, // Orange
  { base: '#9199a5', dark: '#4a505b', light: '#d6dbe3' }, // Grau
  { base: '#44424f', dark: '#17161d', light: '#85839a' }, // Schwarz
  { base: '#f4e5c8', dark: '#b39a70', light: '#fffaf0' }, // Creme
  { base: '#a5714a', dark: '#573520', light: '#dcbb98' }, // Braun
  { base: '#ececf1', dark: '#9393a6', light: '#ffffff' }, // Weiß
]
const EYES = ['#6fd05f', '#f7b731', '#4fb3f6', '#c68bff']

const BODY = 'M15 41 C12 28 25 23 40 24 C54 24 64 28 66 39 C68 51 59 55 46 55 C31 55 17 55 15 41 Z'

interface SpriteProps {
  fur: number
  eye: number
  variant: number // 0 einfarbig, 1 getigert, 2 Socken, 3 Smoking
  role: string
}

/** Halsband bzw. Krone je nach Rolle; (cx, cy) ist der Halsmittelpunkt. */
function Flair({ role, cx, cy, crown }: { role: string; cx: number; cy: number; crown: { x: number; y: number } }) {
  const collar = (color: string) => (
    <path d={`M${cx - 9} ${cy - 3} Q${cx} ${cy + 6} ${cx + 9} ${cy - 3}`} fill="none" stroke={color} strokeWidth="3.200" strokeLinecap="round" />
  )
  return (
    <>
      {role === 'broadcaster' && (
        <path
          transform={`translate(${crown.x} ${crown.y})`}
          d="M-9 8 L-7 -2 L-3.500 3.500 L0 -4 L3.500 3.500 L7 -2 L9 8 Z"
          fill="#ffca28"
          stroke="#b8860b"
          strokeWidth="1.500"
          strokeLinejoin="round"
        />
      )}
      {role === 'moderator' && (
        <g>
          {collar('#3ddc97')}
          <circle cx={cx} cy={cy + 4.500} r="3.800" fill="#3ddc97" stroke="#14754d" strokeWidth="1.200" />
          <path d={`M${cx - 1.800} ${cy + 4.500} l1.500 1.500 l2.500 -3`} fill="none" stroke="#fff" strokeWidth="1.300" strokeLinecap="round" strokeLinejoin="round" />
        </g>
      )}
      {role === 'vip' && (
        <g>
          {collar('#ff6fb5')}
          <path d={`M${cx} ${cy + 1} l4 4 l-4 5 l-4 -5 Z`} fill="#ff6fb5" stroke="#a02763" strokeWidth="1.200" strokeLinejoin="round" />
        </g>
      )}
      {role === 'subscriber' && (
        <g>
          {collar('#b388ff')}
          <path
            transform={`translate(${cx} ${cy + 5})`}
            d="M0 -4.500 L1.400 -1.400 L4.700 -1 L2.300 1.300 L2.900 4.600 L0 3 L-2.900 4.600 L-2.300 1.300 L-4.700 -1 L-1.400 -1.400 Z"
            fill="#b388ff"
            stroke="#5e35b1"
            strokeWidth="1"
            strokeLinejoin="round"
          />
        </g>
      )}
    </>
  )
}

/** Gesicht: Augen, Nase, Mund, Schnurrhaare. (cx, cy) = Mitte zwischen den Augen. */
function Face({ cx, cy, spread, iris, dark }: { cx: number; cy: number; spread: number; iris: string; dark: string }) {
  const eyes = [cx - spread, cx + spread]
  return (
    <g>
      <g className="cat__eyes">
        {eyes.map((x) => (
          <g key={x}>
            <ellipse cx={x} cy={cy} rx="4.300" ry="5" fill="#fff" stroke={dark} strokeWidth=".6" />
            <ellipse cx={x + 0.4} cy={cy + 0.4} rx="3.100" ry="4" fill={iris} />
            <ellipse cx={x + 0.4} cy={cy + 0.4} rx="1.200" ry="3.400" fill="#1d1a2b" />
            <circle cx={x + 1.500} cy={cy - 1.500} r="1.100" fill="#fff" />
          </g>
        ))}
      </g>
      <path d={`M${cx - 2.200} ${cy + 6.500} h4.400 l-2.200 2.800 Z`} fill="#ff7f9f" stroke="#c4506f" strokeWidth=".6" strokeLinejoin="round" />
      <path d={`M${cx} ${cy + 9.300} v1.600 q-3 3 -5.800 1.400 M${cx} ${cy + 10.900} q3 3 5.800 1.400`} fill="none" stroke={dark} strokeWidth="1.200" strokeLinecap="round" />
      <g stroke="#fff" strokeWidth=".9" strokeLinecap="round" opacity=".85">
        <path d={`M${cx - 7} ${cy + 8} l-11 -2.500 M${cx - 7} ${cy + 9.800} l-11 1 M${cx - 7} ${cy + 11.500} l-10 4`} />
        <path d={`M${cx + 7} ${cy + 8} l11 -2.500 M${cx + 7} ${cy + 9.800} l11 1 M${cx + 7} ${cy + 11.500} l10 4`} />
      </g>
      <ellipse cx={cx - spread - 3} cy={cy + 8} rx="3.200" ry="2" fill="#ff8aa8" opacity=".35" />
      <ellipse cx={cx + spread + 3} cy={cy + 8} rx="3.200" ry="2" fill="#ff8aa8" opacity=".35" />
    </g>
  )
}

/**
 * Katze mit zwei Posen: Gehen (Seitenansicht, schaut nach rechts – der Wrapper
 * spiegelt bei Bedarf) und Sitzen (frontal). Welche Pose sichtbar ist, steuert die
 * CSS-Klasse .critter--sitting.
 */
function Sprite({ fur, eye, variant, role }: SpriteProps) {
  const f = FUR[fur % FUR.length]
  const iris = EYES[eye % EYES.length]
  const white = '#fbfaff'
  const sock = variant === 2 ? white : null
  const leg = (cls: string, x: number, top: number, color: string, shade = false) => (
    <g className={`leg ${cls}`}>
      <rect x={x} y={top} width="9" height={67 - top} rx="4.500" fill={color} stroke={f.dark} strokeWidth="1.600" />
      <ellipse cx={x + 4.500} cy="66" rx="6" ry="3.200" fill={sock ?? color} stroke={f.dark} strokeWidth="1.600" />
      {shade && <rect x={x} y={top} width="9" height={67 - top} rx="4.500" fill="#000" opacity=".22" />}
    </g>
  )
  return (
    <svg className="critter__svg" viewBox="0 0 96 72" width="96" height="72" aria-hidden>
      <defs>
        <linearGradient id="cat-shade" x1="0" y1="0" x2="0" y2="1">
          <stop offset=".45" stopColor="#000" stopOpacity="0" />
          <stop offset="1" stopColor="#000" stopOpacity=".26" />
        </linearGradient>
        <clipPath id="cat-body">
          <path d={BODY} />
        </clipPath>
        <clipPath id="cat-sit-body">
          <path d="M28 68 C24 50 31 38 48 38 C65 38 72 50 68 68 Z" />
        </clipPath>
      </defs>
      <ellipse cx="48" cy="68.500" rx="30" ry="3" fill="rgba(0,0,0,.3)" />

      {/* ───── Pose: Gehen ───── */}
      <g className="cat--walk">
        <g className="cat__tail">
          <path d="M17 40 C3 42 -1 28 6 18 C9 13 14 14 14 19" fill="none" stroke={f.dark} strokeWidth="8.400" strokeLinecap="round" />
          <path d="M17 40 C3 42 -1 28 6 18 C9 13 14 14 14 19" fill="none" stroke={f.base} strokeWidth="5.400" strokeLinecap="round" />
          {variant === 1 && <path d="M3 30 l5 1 M3 24 l5 1 M7 18 l4 2" stroke={f.dark} strokeWidth="2" strokeLinecap="round" />}
          {variant === 3 && <path d="M13 15 C11 13 7 14 6 18" fill="none" stroke={white} strokeWidth="5.400" strokeLinecap="round" />}
        </g>

        {/* entferntes Beinpaar (dunkler, hinter dem Körper) */}
        {leg('leg--f2', 31, 44, f.base, true)}
        {leg('leg--b2', 56, 44, f.base, true)}

        <path d={BODY} fill={f.base} stroke={f.dark} strokeWidth="2.200" />
        <g clipPath="url(#cat-body)">
          <ellipse cx="42" cy="53" rx="22" ry="9" fill={variant === 3 || variant === 2 ? white : f.light} opacity=".9" />
          {variant === 1 && (
            <g stroke={f.dark} strokeWidth="3" strokeLinecap="round" opacity=".65" fill="none">
              <path d="M24 22 q1 8 -1 14" />
              <path d="M33 21 q1 9 0 17" />
              <path d="M42 21 q1 9 1 17" />
              <path d="M51 22 q0 8 2 14" />
            </g>
          )}
          <rect x="0" y="0" width="96" height="72" fill="url(#cat-shade)" />
        </g>

        {/* nahes Beinpaar (vor dem Körper) */}
        {leg('leg--b1', 21, 43, f.base)}
        {leg('leg--f1', 48, 44, f.base)}

        <g className="cat__head">
          <path d="M57 22 L58 6 L70 16 Z" fill={f.base} stroke={f.dark} strokeWidth="2.200" strokeLinejoin="round" />
          <path d="M72 16 L84 6 L86 23 Z" fill={f.base} stroke={f.dark} strokeWidth="2.200" strokeLinejoin="round" />
          <path d="M60 17 L60.500 10.500 L66 15 Z" fill="#ff9db5" />
          <path d="M76 15 L82 10.500 L82.500 18 Z" fill="#ff9db5" />
          <path d="M55 30 l-5 3 l5 2 Z M89 30 l5 3 l-5 2 Z" fill={f.base} stroke={f.dark} strokeWidth="1.400" strokeLinejoin="round" />
          <ellipse cx="72" cy="29" rx="17" ry="14" fill={f.base} stroke={f.dark} strokeWidth="2.200" />
          {variant === 3 && <ellipse cx="72" cy="34" rx="9" ry="7" fill={white} />}
          {variant === 1 && (
            <path d="M72 16 v6 M66 17.500 l1.500 5 M78 17.500 l-1.500 5" stroke={f.dark} strokeWidth="2.200" strokeLinecap="round" opacity=".7" />
          )}
          <Face cx={72} cy={28} spread={7} iris={iris} dark={f.dark} />
        </g>
        <Flair role={role} cx={62} cy={42} crown={{ x: 72, y: 11 }} />
      </g>

      {/* ───── Pose: Sitzen (frontal) ───── */}
      <g className="cat--sit">
        <g className="cat__tail cat__tail--sit">
          <path d="M66 66 C86 68 90 50 80 44" fill="none" stroke={f.dark} strokeWidth="8.400" strokeLinecap="round" />
          <path d="M66 66 C86 68 90 50 80 44" fill="none" stroke={f.base} strokeWidth="5.400" strokeLinecap="round" />
          {variant === 1 && <path d="M84 62 l-4 1 M87 56 l-4 1" stroke={f.dark} strokeWidth="2" strokeLinecap="round" />}
        </g>
        <path d="M28 68 C24 50 31 38 48 38 C65 38 72 50 68 68 Z" fill={f.base} stroke={f.dark} strokeWidth="2.200" />
        <g clipPath="url(#cat-sit-body)">
          <ellipse cx="48" cy="58" rx="12" ry="13" fill={variant === 3 || variant === 2 ? white : f.light} opacity=".9" />
          {variant === 1 && (
            <g stroke={f.dark} strokeWidth="3" strokeLinecap="round" opacity=".6">
              <path d="M30 50 l7 2 M30 58 l8 1 M66 50 l-7 2 M66 58 l-8 1" />
            </g>
          )}
          <rect x="0" y="0" width="96" height="72" fill="url(#cat-shade)" />
        </g>
        <ellipse cx="40.500" cy="66" rx="6.500" ry="3.600" fill={sock ?? f.base} stroke={f.dark} strokeWidth="1.600" />
        <ellipse cx="55.500" cy="66" rx="6.500" ry="3.600" fill={sock ?? f.base} stroke={f.dark} strokeWidth="1.600" />
        <g className="cat__head cat__head--sit">
          <path d="M33 24 L32 6 L45 16 Z" fill={f.base} stroke={f.dark} strokeWidth="2.200" strokeLinejoin="round" />
          <path d="M63 24 L64 6 L51 16 Z" fill={f.base} stroke={f.dark} strokeWidth="2.200" strokeLinejoin="round" />
          <path d="M35 18 L34.500 10.500 L41 15.500 Z M61 18 L61.500 10.500 L55 15.500 Z" fill="#ff9db5" />
          <path d="M30 32 l-5 3 l5 2 Z M66 32 l5 3 l-5 2 Z" fill={f.base} stroke={f.dark} strokeWidth="1.400" strokeLinejoin="round" />
          <ellipse cx="48" cy="31" rx="18" ry="14.500" fill={f.base} stroke={f.dark} strokeWidth="2.200" />
          {variant === 3 && <ellipse cx="48" cy="37" rx="9" ry="7" fill={white} />}
          {variant === 1 && <path d="M48 18 v6 M42 19.500 l1.500 5 M54 19.500 l-1.500 5" stroke={f.dark} strokeWidth="2.200" strokeLinecap="round" opacity=".7" />}
          <Face cx={48} cy={30} spread={8} iris={iris} dark={f.dark} />
        </g>
        <Flair role={role} cx={48} cy={45} crown={{ x: 48, y: 11 }} />
      </g>
    </svg>
  )
}

/**
 * Critter-Welt: pro aktivem Chatter läuft ein kleines Wesen über den Bildschirm,
 * zeigt die letzte Nachricht als Sprechblase, springt bei !hype und feiert
 * neue Follower. Parameter: max (maximale Anzahl, Standard 40).
 */
export function CritterWorld() {
  const maxCritters = Math.max(1, numParam('max', 40))
  const critters = useRef<Map<string, Critter>>(new Map())
  const nodes = useRef<Map<string, HTMLDivElement>>(new Map())
  const view = useRef({ w: window.innerWidth, h: window.innerHeight })
  // Wird nur erhöht, wenn sich die MENGE der Critter ändert; die Bewegung pro
  // Frame geht direkt ins DOM, damit React nicht ständig neu rendert.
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
    const { w } = view.current
    const critter: Critter = {
      user,
      role,
      variant: (h >>> 8) % 4,
      fur: (h >>> 4) % FUR.length,
      eye: (h >>> 12) % EYES.length,
      hue: h % 360,
      x: 50 + Math.random() * Math.max(1, w - 100),
      lane: Math.random(),
      vx: (Math.random() < 0.5 ? -1 : 1) * (30 + Math.random() * 30),
      bob: Math.random() * Math.PI * 2,
      speed: 1,
      pauseUntil: 0,
      lastSeen: now,
      jumpUntil: 0,
      celebrateUntil: 0,
      bubbleText: '',
      bubbleUntil: 0,
      shownBubble: '',
      sparkText: 'Neuer Follower! ✨',
      shownSpark: 'Neuer Follower! ✨',
    }
    critters.current.set(user, critter)

    // Nur die zuletzt aktiven Critter behalten.
    if (critters.current.size > maxCritters) {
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
    } else if (ev.kind === 'chat.message') {
      const p = ev.payload as ChatMessage
      if (p.user && !p.text.startsWith('!')) {
        const c = spawnOrTouch(p.user, p.role, now)
        c.bubbleText = clip(p.text)
        c.bubbleUntil = now + BUBBLE_MS
      }
    } else if (ev.kind === 'hype') {
      critters.current.forEach((c) => {
        c.jumpUntil = now + 1100
      })
    } else if (ev.kind === 'latest.follower') {
      const p = ev.payload as { name: string }
      if (p.name) {
        const c = spawnOrTouch(p.name, '', now)
        c.sparkText = 'Neuer Follower! ✨'
        c.celebrateUntil = now + 4500
        c.jumpUntil = now + 1100
      }
    } else if (ev.kind === 'alert') {
      // Follows feiern bereits über latest.follower; alle anderen Alerts hier.
      const p = ev.payload as Alert
      if (p.type === 'follow' || !p.user) return
      if (p.type === 'raid') {
        critters.current.forEach((c) => {
          c.jumpUntil = now + 1600
        })
      }
      const c = spawnOrTouch(p.user, '', now)
      c.sparkText = { sub: 'Neuer Sub! 💜', resub: 'Treuer Sub! 💜', giftsub: 'Sub-Spende! 🎁', cheer: 'Bits! 💎', raid: 'Raid! ⚔️', redeem: 'Belohnung! ✨' }[p.type] ?? '✨'
      c.celebrateUntil = now + 5000
      c.jumpUntil = now + 1100
    }
  })

  // Animationsschleife: Critter bewegen und Transforms direkt ins DOM schreiben.
  useEffect(() => {
    let raf = 0
    let prev = performance.now()
    const tick = (now: number) => {
      const dt = Math.min(0.05, (now - prev) / 1000)
      prev = now
      const { w, h: vh } = view.current

      // Katzen, die sich im Laufstreifen zu nah kommen, weichen in der Tiefe aus,
      // damit sich Namensschilder nicht gegenseitig verdecken.
      const all = Array.from(critters.current.values())
      for (let i = 0; i < all.length; i++) {
        for (let j = i + 1; j < all.length; j++) {
          const a = all[i]
          const b = all[j]
          if (Math.abs(a.x - b.x) < 80 && Math.abs(a.lane - b.lane) < 0.45) {
            const dir = a.lane <= b.lane ? -1 : 1
            a.lane = Math.min(1, Math.max(0, a.lane + dir * dt * 0.7))
            b.lane = Math.min(1, Math.max(0, b.lane - dir * dt * 0.7))
          }
        }
      }

      const remove: string[] = []
      critters.current.forEach((c, user) => {
        if (now - c.lastSeen > IDLE_MS) {
          remove.push(user)
          return
        }
        // Gelegentlich hinsetzen und ausruhen.
        if (now > c.pauseUntil && Math.random() < dt * 0.06) c.pauseUntil = now + 2000 + Math.random() * 3000
        const sitting = now < c.pauseUntil
        if (!sitting) c.x += c.vx * dt
        const margin = 50
        if (c.x < margin) {
          c.x = margin
          c.vx = Math.abs(c.vx)
        } else if (c.x > w - margin) {
          c.x = w - margin
          c.vx = -Math.abs(c.vx)
        }
        c.bob += dt * 9
        const hop = sitting ? 0 : Math.abs(Math.sin(c.bob)) * 2.500
        const y = vh - FLOOR_OFFSET - c.lane * LANE_DEPTH
        const jump = now < c.jumpUntil ? Math.abs(Math.sin(((c.jumpUntil - now) / 1000) * Math.PI * 3)) * 30 : 0

        const node = nodes.current.get(user)
        if (node) {
          node.style.transform = `translate(${c.x}px, ${y - hop - jump}px)`
          node.style.zIndex = String(Math.round(1000 - c.lane * 100))
          node.style.setProperty('--dir', c.vx < 0 ? '-1' : '1')
          if (c.shownSpark !== c.sparkText) {
            const spark = node.querySelector<HTMLDivElement>('.critter__spark')
            if (spark) spark.textContent = c.sparkText
            c.shownSpark = c.sparkText
          }
          node.classList.toggle('critter--sitting', sitting)
          node.classList.toggle('critter--celebrate', now < c.celebrateUntil)

          const bubble = node.querySelector<HTMLDivElement>('.critter__bubble')
          if (bubble) {
            const on = now < c.bubbleUntil
            if (on && c.shownBubble !== c.bubbleText) {
              bubble.textContent = c.bubbleText
              c.shownBubble = c.bubbleText
            }
            bubble.classList.toggle('is-on', on)
          }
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
            <div className="critter__bubble" />
            <div className="critter__flip">
              <Sprite fur={c.fur} eye={c.eye} variant={c.variant} role={c.role} />
            </div>
            <div className="critter__name">{c.user}</div>
            <div className="critter__spark">{c.sparkText}</div>
          </div>
        </div>
      ))}
    </div>
  )
}
