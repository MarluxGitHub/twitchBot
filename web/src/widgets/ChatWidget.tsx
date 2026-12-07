import { useEffect, useRef, useState } from 'react'
import { useEventStream } from '../useEventStream'
import { numParam, param } from '../config'
import type { ChatMessage } from '../types'

interface Entry extends ChatMessage {
  key: string
  expires: number // Date.now()-Zeitstempel, 0 = nie
}

const EMOTE_URL = (id: string) => `https://static-cdn.jtvnw.net/emoticons/v2/${id}/default/dark/2.0`

/** Zerlegt Text anhand der Emote-Positionen (Codepoints) in Text- und Bild-Teile. */
function renderText(m: ChatMessage) {
  const chars = Array.from(m.text)
  if (!m.emotes?.length) return m.text
  const out: React.ReactNode[] = []
  let cursor = 0
  m.emotes.forEach((e, i) => {
    if (e.start < cursor || e.end >= chars.length) return
    if (e.start > cursor) out.push(chars.slice(cursor, e.start).join(''))
    out.push(<img key={i} className="chat__emote" src={EMOTE_URL(e.id)} alt={chars.slice(e.start, e.end + 1).join('')} />)
    cursor = e.end + 1
  })
  if (cursor < chars.length) out.push(chars.slice(cursor).join(''))
  return out
}

/**
 * Chat-Overlay. Parameter: max (Anzahl Nachrichten, Standard 8), ttl (Sekunden bis
 * zum Ausblenden, Standard 45, 0 = nie), commands=1 (auch !Befehle anzeigen),
 * hide=name1,name2 (Nutzer ausblenden, z. B. andere Bots).
 */
export function ChatWidget() {
  const max = Math.max(1, numParam('max', 8))
  const ttl = numParam('ttl', 45) * 1000
  const showCommands = param('commands') === '1'
  const hidden = new Set(param('hide').toLowerCase().split(',').filter(Boolean))

  const [entries, setEntries] = useState<Entry[]>([])
  const seq = useRef(0)

  useEventStream((ev) => {
    if (ev.kind !== 'chat.message') return
    const m = ev.payload as ChatMessage
    if (!showCommands && m.text.startsWith('!')) return
    if (hidden.has(m.user.toLowerCase())) return
    const key = `${m.id || 'm'}-${seq.current++}`
    setEntries((prev) => [...prev, { ...m, key, expires: ttl > 0 ? Date.now() + ttl : 0 }].slice(-max))
  })

  // Abgelaufene Nachrichten entfernen.
  useEffect(() => {
    if (ttl <= 0) return
    const id = window.setInterval(() => {
      const now = Date.now()
      setEntries((prev) => (prev.some((e) => e.expires && e.expires < now) ? prev.filter((e) => !e.expires || e.expires >= now) : prev))
    }, 1000)
    return () => window.clearInterval(id)
  }, [ttl])

  return (
    <div className="chat">
      {entries.map((e) => (
        <div key={e.key} className={`card chat__msg chat__msg--${e.role || 'viewer'}${e.isAction ? ' is-action' : ''}`}>
          <span className="chat__name" style={{ color: e.color || 'var(--accent-2)' }}>
            {e.user}
          </span>
          <span className="chat__text">{renderText(e)}</span>
        </div>
      ))}
    </div>
  )
}
