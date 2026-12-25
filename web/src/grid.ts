export type Block = { id: number; zone: number; startMs: number; endMs: number; level: number; span?: number; curve?: string }
export type Group = { name: string; start: number; count: number; band: string; label?: string }
export type Grid = { frames: number; z: Float32Array[] }

const FPS = 60

/** Light level (0-4) of zone z at time t (ms) for one block. Keep in sync with levelAt in internal/glyph/blocks.go. */
export function levelAt(b: Block, z: number, t: number): number {
  const span = b.span ?? 1, i = z - b.zone
  if (i < 0 || i >= span || t < b.startMs || t >= b.endMs) return 0
  const u = (t - b.startMs) / (b.endMs - b.startMs)
  switch (b.curve) {
    case 'fade': return b.level * (1 - u * u)
    case 'sweep': {
      const r = span > 1 ? (0.35 * i) / (span - 1) : 0
      return u < r ? 0 : b.level * Math.pow(1 - (u - r) / (1 - r), 2.5)
    }
    case 'gauge': return i >= span - Math.ceil(span * (1 - 0.75 * u)) ? b.level : 0
  }
  return b.level
}

/** Per-zone, per-frame lit level (0-4), so preview and heat rows are O(1) lookups. */
export function buildGrid(blocks: Block[], zones: number, durMs: number): Grid {
  const frames = Math.ceil((durMs * FPS) / 1000)
  const z = Array.from({ length: zones }, () => new Float32Array(frames))
  for (const b of blocks) {
    const a = Math.max(0, Math.floor((b.startMs * FPS) / 1000)), e = Math.min(frames, Math.ceil((b.endMs * FPS) / 1000))
    for (let k = b.zone; k < b.zone + (b.span ?? 1); k++) {
      const row = z[k]
      if (!row) continue
      for (let f = a; f < e; f++) {
        const v = levelAt(b, k, Math.floor((f * 1000) / FPS))
        if (v > row[f]) row[f] = v
      }
    }
  }
  return { frames, z }
}

export const zoneLevel = (g: Grid, zone: number, ms: number): number => {
  const f = Math.floor((ms * FPS) / 1000)
  return f < 0 || f >= g.frames ? 0 : g.z[zone]?.[f] ?? 0
}

/** Lit fraction (0-1) of a strip: sum of levels / (zones * 4). */
export const stripFill = (g: Grid, grp: Group, ms: number): number => {
  let s = 0
  for (let i = 0; i < grp.count; i++) s += zoneLevel(g, grp.start + i, ms)
  return s / (grp.count * 4)
}
