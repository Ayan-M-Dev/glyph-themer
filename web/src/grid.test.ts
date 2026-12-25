import { expect, test } from 'vitest'
import { buildGrid, zoneLevel, stripFill } from './grid'

const groups = [{ name: 'A', start: 0, count: 2, band: 'bass' }, { name: 'B', start: 2, count: 2, band: 'mid' }]

test('grid reflects block coverage at 60fps', () => {
  const g = buildGrid([{ id: 1, zone: 1, startMs: 0, endMs: 500, level: 3 }], 4, 1000)
  expect(zoneLevel(g, 1, 100)).toBe(3)
  expect(zoneLevel(g, 1, 600)).toBe(0)
  expect(zoneLevel(g, 0, 100)).toBe(0)
})
test('overlapping blocks take the max level', () => {
  const g = buildGrid([{ id: 1, zone: 0, startMs: 0, endMs: 500, level: 1 }, { id: 2, zone: 0, startMs: 200, endMs: 400, level: 4 }], 4, 1000)
  expect(zoneLevel(g, 0, 300)).toBe(4)
  expect(zoneLevel(g, 0, 100)).toBe(1)
})
test('strip fill is the lit fraction of the strip', () => {
  const g = buildGrid([{ id: 1, zone: 0, startMs: 0, endMs: 500, level: 4 }, { id: 2, zone: 1, startMs: 0, endMs: 500, level: 4 }], 4, 1000)
  expect(stripFill(g, groups[0], 100)).toBe(1)
  expect(stripFill(g, groups[1], 100)).toBe(0)
})
test('out of range time is dark', () => {
  const g = buildGrid([], 4, 1000)
  expect(zoneLevel(g, 0, 5000)).toBe(0)
  expect(zoneLevel(g, 0, -10)).toBe(0)
})

import { it as it2, expect as expect2 } from 'vitest'
import { levelAt } from './grid'
it2('a spanning block lights every zone it covers', () => {
  const g = buildGrid([{ id: 1, zone: 1, span: 3, startMs: 0, endMs: 100, level: 4 }], 6, 200)
  expect2([0, 1, 2, 3, 4, 5].map((z) => zoneLevel(g, z, 50))).toEqual([0, 4, 4, 4, 0, 0])
})

it2('curves match the backend: fade falls, sweep reaches later zones later, gauge steps down', () => {
  const fade = { id: 1, zone: 0, startMs: 0, endMs: 400, level: 4, curve: 'fade' }
  expect2(levelAt(fade, 0, 0)).toBe(4)
  expect2(levelAt(fade, 0, 100)).toBeGreaterThan(levelAt(fade, 0, 200))
  const sw = { id: 2, zone: 0, span: 10, startMs: 0, endMs: 400, level: 4, curve: 'sweep' }
  expect2([levelAt(sw, 9, 5), levelAt(sw, 9, 160) > 0, levelAt(sw, 0, 5) > 0]).toEqual([0, true, true])
  const gg = { id: 3, zone: 0, span: 8, startMs: 0, endMs: 800, level: 4, curve: 'gauge' }
  const n = (t: number) => [0, 1, 2, 3, 4, 5, 6, 7].filter((z) => levelAt(gg, z, t) > 0).length
  expect2([n(0), n(799) < n(400), n(799) >= 1]).toEqual([8, true, true])
})
