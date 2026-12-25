export type Range = { startMs: number; endMs: number }

export const cutRange = (keep: Range[], s: number, e: number): Range[] =>
  keep.flatMap((r) => {
    if (e <= r.startMs || s >= r.endMs) return [r]
    const out: Range[] = []
    if (s > r.startMs) out.push({ startMs: r.startMs, endMs: s })
    if (e < r.endMs) out.push({ startMs: e, endMs: r.endMs })
    return out
  })

export const trimTo = (keep: Range[], s: number, e: number): Range[] =>
  keep
    .map((r) => ({ startMs: Math.max(r.startMs, s), endMs: Math.min(r.endMs, e) }))
    .filter((r) => r.endMs > r.startMs)

export const totalMs = (keep: Range[]) => keep.reduce((a, r) => a + r.endMs - r.startMs, 0)

/** Where playback should be: t if kept, the start of the next kept range, or null past the end. */
export const nextKept = (keep: Range[], t: number): number | null => {
  for (const r of keep) {
    if (t < r.startMs) return r.startMs
    if (t < r.endMs) return t
  }
  return null
}
