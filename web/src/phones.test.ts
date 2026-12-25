import { expect, test } from 'vitest'
import { geometry, GEOMETRY_IDS } from './phones'

const zones: Record<string, number> = { phone3a: 36, phone2a: 26, phone2aplus: 26, phone2: 33, phone1: 5 }

test('every supported phone has exactly one shape per zone', () => {
  expect(GEOMETRY_IDS.sort()).toEqual(Object.keys(zones).sort())
  for (const [id, n] of Object.entries(zones)) {
    const g = geometry(id)
    expect(g.zones.length, id).toBe(n)
    for (const z of g.zones) expect(z.d, id).toMatch(/^M[\d. -]+[A-Z ]/)
  }
})
test('unknown phone falls back to the default phone', () => {
  expect(geometry('nope').zones.length).toBe(36)
})
