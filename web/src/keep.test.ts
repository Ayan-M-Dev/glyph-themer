import { expect, test } from 'vitest'
import { cutRange, trimTo, totalMs, nextKept } from './keep'

test('cut splits a range', () => {
  expect(cutRange([{ startMs: 0, endMs: 3000 }], 1000, 2000)).toEqual([{ startMs: 0, endMs: 1000 }, { startMs: 2000, endMs: 3000 }])
})
test('cut across several ranges and edges', () => {
  const k = [{ startMs: 0, endMs: 1000 }, { startMs: 2000, endMs: 3000 }]
  expect(cutRange(k, 500, 2500)).toEqual([{ startMs: 0, endMs: 500 }, { startMs: 2500, endMs: 3000 }])
})
test('cut everything leaves empty', () => {
  expect(cutRange([{ startMs: 0, endMs: 1000 }], 0, 1000)).toEqual([])
})
test('trim keeps only the selection', () => {
  const k = [{ startMs: 0, endMs: 1000 }, { startMs: 2000, endMs: 3000 }]
  expect(trimTo(k, 500, 2500)).toEqual([{ startMs: 500, endMs: 1000 }, { startMs: 2000, endMs: 2500 }])
})
test('total length', () => {
  expect(totalMs([{ startMs: 0, endMs: 1000 }, { startMs: 2000, endMs: 3500 }])).toBe(2500)
})
test('playback skips cut gaps', () => {
  const k = [{ startMs: 0, endMs: 1000 }, { startMs: 2000, endMs: 3000 }]
  expect(nextKept(k, 500)).toBe(500)
  expect(nextKept(k, 1200)).toBe(2000)
  expect(nextKept(k, 3100)).toBeNull()
})
