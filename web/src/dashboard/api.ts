/** Dünne Hülle um die Dashboard-API des Bots. Schreibende Aufrufe senden immer JSON. */
export interface CommandDTO {
  name: string
  response: string
  cooldown: number
  level: string
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method,
    headers: method === 'GET' || method === 'DELETE' ? undefined : { 'Content-Type': 'application/json' },
    body: method === 'GET' || method === 'DELETE' ? undefined : JSON.stringify(body ?? {}),
  })
  if (!res.ok) throw new Error((await res.text()).trim() || `Fehler ${res.status}`)
  if (res.status === 204) return undefined as T
  return (await res.json()) as T
}

export const api = {
  listCommands: () => call<CommandDTO[]>('GET', '/api/commands'),
  saveCommand: (c: CommandDTO) =>
    call<CommandDTO>('PUT', `/api/commands/${encodeURIComponent(c.name)}`, { response: c.response, cooldown: c.cooldown, level: c.level }),
  deleteCommand: (name: string) => call<void>('DELETE', `/api/commands/${encodeURIComponent(name)}`),
  counter: (name: string, action: 'add' | 'set' | 'reset', value = 0) =>
    call<Record<string, number>>('POST', `/api/counters/${encodeURIComponent(name)}`, { action, value }),
  setOverlay: (name: string, visible: boolean) => call<void>('POST', `/api/overlays/${encodeURIComponent(name)}`, { visible }),
  hype: () => call<void>('POST', '/api/hype'),
  testAlert: (type: string, extra: Record<string, unknown> = {}) => call<void>('POST', '/api/test-alert', { type, ...extra }),
}
