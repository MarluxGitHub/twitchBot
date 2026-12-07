export interface BusEvent {
  kind: string
  payload: unknown
  time: string
}

export interface StreamStats {
  live: boolean
  viewers: number
  startedAt: string
  title: string
  game: string
}

export interface LatestFollower {
  name: string
  total: number
}

export interface Emote {
  id: string
  start: number
  end: number
}

export interface ChatMessage {
  id: string
  user: string
  role: string
  color: string
  text: string
  emotes?: Emote[]
  isAction?: boolean
}

export type AlertType = 'follow' | 'sub' | 'resub' | 'giftsub' | 'cheer' | 'raid' | 'redeem'

export interface Alert {
  type: AlertType
  user: string
  amount?: number
  tier?: string
  message?: string
  reward?: string
  test?: boolean
}

export interface RecentAlert extends Alert {
  time: string
}
