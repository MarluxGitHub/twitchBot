/**
 * Kleine Alert-Klänge per WebAudio – keine Audio-Dateien nötig. Jeder Typ hat
 * eine eigene kurze Tonfolge. OBS' Browserquelle darf ohne Nutzergeste abspielen;
 * in einem normalen Browser-Tab bleibt es still, bis man einmal klickt.
 */
import type { AlertType } from './types'

let ctx: AudioContext | null = null

const MELODIES: Record<AlertType, number[]> = {
  follow: [660, 880],
  sub: [523, 659, 784],
  resub: [523, 659, 784, 1047],
  giftsub: [784, 988, 1175, 1568],
  cheer: [880, 1175],
  raid: [392, 392, 523, 659, 784],
  redeem: [740, 988],
}

export function playAlertSound(type: AlertType, volume = 0.35) {
  if (volume <= 0) return
  try {
    ctx ??= new AudioContext()
    if (ctx.state === 'suspended') void ctx.resume()
    const start = ctx.currentTime + 0.02
    MELODIES[type].forEach((freq, i) => {
      const t = start + i * 0.13
      const osc = ctx!.createOscillator()
      const gain = ctx!.createGain()
      osc.type = 'triangle'
      osc.frequency.value = freq
      gain.gain.setValueAtTime(0.0001, t)
      gain.gain.exponentialRampToValueAtTime(volume, t + 0.02)
      gain.gain.exponentialRampToValueAtTime(0.0001, t + 0.32)
      osc.connect(gain).connect(ctx!.destination)
      osc.start(t)
      osc.stop(t + 0.36)
    })
  } catch {
    // Audio nicht verfügbar – Alert bleibt trotzdem sichtbar.
  }
}
