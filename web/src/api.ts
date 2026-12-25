import type { Block, Group } from './grid'
import type { Range } from './keep'

export type Device = { id: string; name: string; zones: number; cols: string; status: string; groups: Group[] }
export type Section = { startMs: number; endMs: number; energy: number; repeat: number }
/** What we heard: tempo, beat grid and song sections (ms). analyzer = 'builtin' or the stem/beat model. */
export type Structure = { analyzer: string; bpm: number; beats: number[]; downbeats: number[]; sections: Section[] }
export type Analysis = Structure & { id: string; durationMs: number; external: 'off' | 'running' | 'done' | 'failed'; peaks: number[]; device: Device; blocks: Block[]; suggest: Range }
export type Generated = Structure & { blocks: Block[] }

async function check(r: Response) {
  if (r.ok) return r
  const msg = (await r.text()).trim()
  throw new Error(r.status === 429 ? 'Slow down a little and try again in a few seconds.' : msg || `Server error (${r.status})`)
}
const net = (e: unknown): never => {
  throw e instanceof TypeError ? new Error("Can't reach the server. Check that it is running.") : e
}

export const devices = (): Promise<Device[]> => fetch('/api/devices').then(check).then((r) => r.json(), net)
export const analyze = (f: File, device: string): Promise<Analysis> => {
  const fd = new FormData(); fd.append('device', device); fd.append('file', f)
  return fetch('/api/analyze', { method: 'POST', body: fd }).then(check).then((r) => r.json(), net)
}
export const regenerate = (id: string, device: string, gains: Record<string, number>, tempoScale = 1, density = 1): Promise<Generated> =>
  fetch('/api/generate', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ id, device, gains, tempoScale, density }) })
    .then(check).then((r) => r.json(), net)
export const analysisStatus = (id: string): Promise<{ state: 'off' | 'running' | 'done' | 'failed' } & Partial<Structure>> =>
  fetch(`/api/analysis/${id}`).then(check).then((r) => r.json(), net)
export const exportOgg = (body: object): Promise<Blob> =>
  fetch('/api/export', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
    .then(check).then((r) => r.blob(), net)
