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
