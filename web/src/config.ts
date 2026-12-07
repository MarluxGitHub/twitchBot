/**
 * Overlay-Konfiguration per URL-Parameter, damit jede Browser-Quelle in OBS
 * ohne Rebuild angepasst werden kann, z. B.
 *   /overlay/deaths?theme=neon&accent=%23ff3d81&scale=1.4&label=Tode
 *
 * Gemeinsame Parameter:
 *   theme   dark (Standard) | light | neon | minimal
 *   accent  Akzentfarbe, z. B. %23ff3d81 (URL-kodiertes #)
 *   scale   Skalierungsfaktor, z. B. 1.5
 *   demo    1 = Fake-Daten statt Bot-Verbindung (zum Positionieren in OBS)
 */
export const params = new URLSearchParams(window.location.search)

export const isDemo = params.has('demo') && params.get('demo') !== '0'

export function param(name: string, fallback = ''): string {
  return params.get(name) ?? fallback
}

export function numParam(name: string, fallback: number): number {
  const v = Number(params.get(name))
  return Number.isFinite(v) && params.has(name) ? v : fallback
}

const THEMES = ['dark', 'light', 'neon', 'minimal']

/** applyTheme überträgt theme/accent/scale auf das Dokument (einmal beim Start). */
export function applyTheme() {
  const root = document.documentElement
  const theme = param('theme', 'dark')
  root.dataset.theme = THEMES.includes(theme) ? theme : 'dark'

  const accent = param('accent')
  if (/^#?[0-9a-fA-F]{3,8}$/.test(accent)) {
    root.style.setProperty('--accent', accent.startsWith('#') ? accent : `#${accent}`)
  }
  const scale = numParam('scale', 1)
  if (scale > 0.2 && scale < 6) root.style.setProperty('--scale', String(scale))
}
