import type { ReactNode } from 'react'
import type { Alert, AlertType } from './types'
import { BitsIcon, GiftIcon, HeartIcon, RaidIcon, SparkleIcon, StarIcon } from './components/icons'

/** Darstellung eines Alert-Typs: Icon, Farbe und deutsche Texte. */
export interface AlertInfo {
  color: string
  icon: ReactNode
  /** Kurzer Satz hinter dem Namen, z. B. „folgt jetzt!“. */
  verb: string
  /** Optionale zweite Zeile (Nachricht, Details). */
  detail?: string
}

const fmt = (n: number) => n.toLocaleString('de-DE')

function tierText(a: Alert): string {
  if (a.tier === 'prime') return 'mit Prime'
  return a.tier ? `Stufe ${a.tier}` : ''
}

export function alertInfo(a: Alert): AlertInfo {
  const n = a.amount ?? 0
  switch (a.type) {
    case 'follow':
      return { color: '#c9a4ff', icon: <HeartIcon />, verb: 'folgt jetzt!' }
    case 'sub':
      return { color: '#b388ff', icon: <StarIcon />, verb: `hat abonniert${a.tier ? ` (${tierText(a)})` : ''}!` }
    case 'resub':
      return {
        color: '#b388ff',
        icon: <StarIcon />,
        verb: n > 1 ? `ist seit ${fmt(n)} Monaten dabei!` : 'hat verlängert!',
        detail: a.message || undefined,
      }
    case 'giftsub':
      return { color: '#ff6fb5', icon: <GiftIcon />, verb: n === 1 ? 'verschenkt einen Sub!' : `verschenkt ${fmt(n)} Subs!` }
    case 'cheer':
      return { color: '#4fc3f7', icon: <BitsIcon />, verb: `spendet ${fmt(n)} Bits!`, detail: a.message || undefined }
    case 'raid':
      return { color: '#ffb74d', icon: <RaidIcon />, verb: `raidet mit ${fmt(n)} Zuschauern!` }
    case 'redeem':
      return { color: '#3ddc97', icon: <SparkleIcon />, verb: `löst „${a.reward ?? 'Belohnung'}“ ein`, detail: a.message || undefined }
  }
}

export const ALERT_TYPES: AlertType[] = ['follow', 'sub', 'resub', 'giftsub', 'cheer', 'raid', 'redeem']
