import { useCallback, useEffect, useMemo, useState } from 'react'
import { api, type CommandDTO } from './api'
import { OVERLAYS } from '../overlayMeta'
import { useOverlayState } from '../useOverlayState'
import { useHiddenOverlays } from '../visibility'
import './dashboard.css'

const ALERT_BUTTONS: { type: string; label: string; extra?: Record<string, unknown> }[] = [
  { type: 'follow', label: 'Follow' },
  { type: 'sub', label: 'Sub', extra: { tier: '1' } },
  { type: 'resub', label: 'Resub', extra: { amount: 14, tier: '1', message: 'Schon über ein Jahr dabei!' } },
  { type: 'giftsub', label: 'Gift-Subs', extra: { amount: 5, tier: '1' } },
  { type: 'cheer', label: 'Cheer', extra: { amount: 500, message: 'Cheer500 weiter so!' } },
  { type: 'raid', label: 'Raid', extra: { amount: 42 } },
  { type: 'redeem', label: 'Kanalpunkte', extra: { reward: 'Trink einen Schluck Wasser' } },
]

const LEVELS = [
  { value: '', label: 'Alle' },
  { value: 'sub', label: 'Subs' },
  { value: 'vip', label: 'VIPs' },
  { value: 'mod', label: 'Mods' },
]

/** Kleine Statusmeldung, die nach ein paar Sekunden verschwindet. */
function useToast() {
  const [toast, setToast] = useState<{ text: string; error: boolean } | null>(null)
  useEffect(() => {
    if (!toast) return
    const t = window.setTimeout(() => setToast(null), 3500)
    return () => window.clearTimeout(t)
  }, [toast])
  return { toast, show: (text: string, error = false) => setToast({ text, error }) }
}

export function Dashboard() {
  const { counters, stream, follower, connected } = useOverlayState()
  const { toast, show } = useToast()

  const run = useCallback(
    async (label: string, fn: () => Promise<unknown>) => {
      try {
        await fn()
        show(label)
      } catch (e) {
        show((e as Error).message, true)
      }
    },
    [show],
  )

  return (
    <div className="dash">
      <header className="dash__head">
        <h1>Dashboard</h1>
        <span className={`pill ${connected ? 'pill--ok' : 'pill--bad'}`}>{connected ? 'Bot verbunden' : 'Keine Verbindung'}</span>
        <a href="/">Overlay-Übersicht</a>
      </header>

      <section className="dash__stats">
        <Stat label="Stream" value={stream?.live ? 'LIVE' : 'Offline'} tone={stream?.live ? 'live' : ''} />
        <Stat label="Zuschauer" value={stream?.live ? String(stream.viewers) : '–'} />
        <Stat label="Spiel" value={stream?.live && stream.game ? stream.game : '–'} />
        <Stat label="Letzter Follower" value={follower?.name ?? '–'} />
        <Stat label="Follower gesamt" value={follower ? follower.total.toLocaleString('de-DE') : '–'} />
      </section>

      <div className="dash__grid">
        <section className="panel">
          <h2>Todeszähler</h2>
          <p className="panel__big">{counters['deaths'] ?? 0}</p>
          <div className="row">
            <button onClick={() => run('Zähler erhöht', () => api.counter('deaths', 'add', 1))}>+1</button>
            <button onClick={() => run('Zähler verringert', () => api.counter('deaths', 'add', -1))}>−1</button>
            <button className="danger" onClick={() => window.confirm('Todeszähler wirklich auf 0 setzen?') && run('Zähler zurückgesetzt', () => api.counter('deaths', 'reset'))}>
              Reset
            </button>
          </div>
        </section>

        <section className="panel">
          <h2>Test-Alerts</h2>
          <p className="muted">Löst den Alert in allen offenen Alert-Overlays aus – ohne echtes Ereignis.</p>
          <div className="row row--wrap">
            {ALERT_BUTTONS.map((a) => (
              <button key={a.type} onClick={() => run(`${a.label}-Alert ausgelöst`, () => api.testAlert(a.type, { user: 'TestUser', ...a.extra }))}>
                {a.label}
              </button>
            ))}
          </div>
          <div className="row">
            <button className="accent" onClick={() => run('Hype gestartet', api.hype)}>
              Hype! ✨
            </button>
            <span className="muted">lässt alle Katzen springen</span>
          </div>
        </section>
      </div>

      <OverlaySwitches run={run} />
      <CommandsPanel run={run} />
      <UrlBuilder />

      {toast && <div className={`toast${toast.error ? ' toast--error' : ''}`}>{toast.text}</div>}
    </div>
  )
}

function Stat({ label, value, tone = '' }: { label: string; value: string; tone?: string }) {
  return (
    <div className={`stat ${tone ? `stat--${tone}` : ''}`}>
      <span className="stat__label">{label}</span>
      <span className="stat__value">{value}</span>
    </div>
  )
}

type Run = (label: string, fn: () => Promise<unknown>) => Promise<void>

/** Schalter, mit denen jedes Overlay ein- oder ausgeblendet wird (wirkt sofort in OBS). */
function OverlaySwitches({ run }: { run: Run }) {
  const { hidden } = useHiddenOverlays()
  return (
    <section className="panel">
      <h2>Overlays ein/aus</h2>
      <p className="muted">
        Blendet das Overlay in OBS weich aus bzw. ein – die Quelle bleibt bestehen. Gleiches geht im Chat mit <code>!overlay tode aus</code>.
      </p>
      <div className="switches">
        {OVERLAYS.map((o) => {
          const name = o.path.replace('/overlay/', '')
          const on = !hidden.has(name)
          return (
            <label key={name} className={`switch${on ? ' is-on' : ''}`}>
              <input type="checkbox" checked={on} onChange={() => run(`${o.title} ${on ? 'ausgeblendet' : 'eingeblendet'}`, () => api.setOverlay(name, !on))} />
              <span className="switch__track" aria-hidden />
              <span>{o.title}</span>
            </label>
          )
        })}
      </div>
    </section>
  )
}

function CommandsPanel({ run }: { run: Run }) {
  const [commands, setCommands] = useState<CommandDTO[]>([])
  const [draft, setDraft] = useState<CommandDTO>({ name: '', response: '', cooldown: 0, level: '' })
  const [loaded, setLoaded] = useState(false)

  const reload = useCallback(async () => {
    try {
      setCommands(await api.listCommands())
    } catch {
      /* Bot nicht erreichbar – Liste bleibt leer */
    }
    setLoaded(true)
  }, [])
  useEffect(() => void reload(), [reload])

  const patch = (name: string, change: Partial<CommandDTO>) => setCommands((cs) => cs.map((c) => (c.name === name ? { ...c, ...change } : c)))

  return (
    <section className="panel">
      <h2>Befehle</h2>
      <p className="muted">
        Eigene Textbefehle. Variablen: <code>$user</code> <code>$touser</code> <code>$args</code> <code>$channel</code> <code>$uptime</code> <code>$deaths</code>
      </p>
      <table className="cmds">
        <thead>
          <tr>
            <th>Befehl</th>
            <th>Antwort</th>
            <th>Cooldown (s)</th>
            <th>Wer darf?</th>
            <th />
          </tr>
        </thead>
        <tbody>
          {loaded && commands.length === 0 && (
            <tr>
              <td colSpan={5} className="muted">
                Noch keine eigenen Befehle.
              </td>
            </tr>
          )}
          {commands.map((c) => (
            <tr key={c.name}>
              <td>
                <code>!{c.name}</code>
              </td>
              <td>
                <input value={c.response} onChange={(e) => patch(c.name, { response: e.target.value })} />
              </td>
              <td>
                <input type="number" min={0} max={3600} value={c.cooldown} onChange={(e) => patch(c.name, { cooldown: Number(e.target.value) })} />
              </td>
              <td>
                <select value={c.level} onChange={(e) => patch(c.name, { level: e.target.value })}>
                  {LEVELS.map((l) => (
                    <option key={l.value} value={l.value}>
                      {l.label}
                    </option>
                  ))}
                </select>
              </td>
              <td className="cmds__actions">
                <button onClick={() => run(`!${c.name} gespeichert`, () => api.saveCommand(c))}>Speichern</button>
                <button className="danger" onClick={() => window.confirm(`!${c.name} wirklich löschen?`) && run(`!${c.name} gelöscht`, async () => { await api.deleteCommand(c.name); await reload() })}>
                  Löschen
                </button>
              </td>
            </tr>
          ))}
          <tr className="cmds__new">
            <td>
              <input placeholder="name" value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value.replace(/^!/, '') })} />
            </td>
            <td>
              <input placeholder="Antwort, z. B. Hi $user!" value={draft.response} onChange={(e) => setDraft({ ...draft, response: e.target.value })} />
            </td>
            <td>
              <input type="number" min={0} max={3600} value={draft.cooldown} onChange={(e) => setDraft({ ...draft, cooldown: Number(e.target.value) })} />
            </td>
            <td>
              <select value={draft.level} onChange={(e) => setDraft({ ...draft, level: e.target.value })}>
                {LEVELS.map((l) => (
                  <option key={l.value} value={l.value}>
                    {l.label}
                  </option>
                ))}
              </select>
            </td>
            <td className="cmds__actions">
              <button
                className="accent"
                disabled={!draft.name || !draft.response}
                onClick={() =>
                  run(`!${draft.name} angelegt`, async () => {
                    await api.saveCommand(draft)
                    setDraft({ name: '', response: '', cooldown: 0, level: '' })
                    await reload()
                  })
                }
              >
                Anlegen
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </section>
  )
}

function UrlBuilder() {
  const [path, setPath] = useState(OVERLAYS[0].path)
  const [theme, setTheme] = useState('dark')
  const [accent, setAccent] = useState('')
  const [scale, setScale] = useState('1')
  const [extra, setExtra] = useState('')
  const [demo, setDemo] = useState(true)
  const [copied, setCopied] = useState(false)

  const meta = OVERLAYS.find((o) => o.path === path)!

  const build = useCallback(
    (withDemo: boolean, absolute: boolean) => {
      const q = new URLSearchParams()
      if (theme !== 'dark') q.set('theme', theme)
      if (accent) q.set('accent', accent)
      if (scale && scale !== '1') q.set('scale', scale)
      if (withDemo) q.set('demo', '1')
      // Zusatzparameter stehen schon im Format a=b&c=d – ungeprüft anhängen wäre
      // fehleranfällig, deshalb über URLSearchParams einlesen.
      new URLSearchParams(extra).forEach((v, k) => q.set(k, v))
      const qs = q.toString()
      // OBS bekommt eine absolute URL mit 127.0.0.1 statt "localhost": Letzteres
      // löst oft zuerst zu ::1 (IPv6) auf, wo gern ein anderer Dienst (z. B. Docker)
      // denselben Port belegt, während der Bot nur auf 127.0.0.1 lauscht.
      const origin = location.origin.replace('//localhost', '//127.0.0.1')
      return `${absolute ? origin : ''}${path}${qs ? `?${qs}` : ''}`
    },
    [path, theme, accent, scale, extra],
  )

  const obsUrl = useMemo(() => build(false, true), [build])
  // Die Vorschau lädt relativ zur aktuellen Seite (funktioniert auch im Dev-Server).
  const previewUrl = useMemo(() => build(demo, false), [build, demo])

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(obsUrl)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1800)
    } catch {
      window.prompt('URL kopieren:', obsUrl)
    }
  }

  return (
    <section className="panel">
      <h2>Overlay-URL für OBS</h2>
      <p className="muted">Als Browserquelle in OBS einfügen. Empfohlene Größe: <strong>{meta.size}</strong> – {meta.text}</p>
      <div className="builder">
        <label>
          Overlay
          <select
            value={path}
            onChange={(e) => {
              setPath(e.target.value)
              setExtra('')
            }}
          >
            {OVERLAYS.map((o) => (
              <option key={o.path} value={o.path}>
                {o.title}
              </option>
            ))}
          </select>
        </label>
        <label>
          Theme
          <select value={theme} onChange={(e) => setTheme(e.target.value)}>
            <option value="dark">Dunkel</option>
            <option value="light">Hell</option>
            <option value="neon">Neon</option>
            <option value="minimal">Minimal (ohne Kasten)</option>
          </select>
        </label>
        <label>
          Akzentfarbe
          <span className="row">
            <input type="color" value={accent || '#9146ff'} onChange={(e) => setAccent(e.target.value)} />
            {accent && <button onClick={() => setAccent('')}>Zurücksetzen</button>}
          </span>
        </label>
        <label>
          Größe (Faktor)
          <input type="number" min={0.5} max={4} step={0.1} value={scale} onChange={(e) => setScale(e.target.value)} />
        </label>
        <label className="builder__wide">
          Weitere Parameter
          <input placeholder={meta.extra} value={extra} onChange={(e) => setExtra(e.target.value)} />
        </label>
      </div>

      <div className="row">
        <input className="url" readOnly value={obsUrl} onFocus={(e) => e.currentTarget.select()} />
        <button className="accent" onClick={copy}>
          {copied ? 'Kopiert ✓' : 'Kopieren'}
        </button>
      </div>

      <label className="check">
        <input type="checkbox" checked={demo} onChange={(e) => setDemo(e.target.checked)} /> Vorschau mit Demo-Daten
      </label>
      <iframe className="preview" title="Vorschau" src={previewUrl} />
    </section>
  )
}
