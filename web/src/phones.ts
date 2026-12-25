// Schematic back-of-phone drawings, one path per Glyph zone, in a 100x210 box.
// Zone indices and strip order come from Nothing's Glyph Developer Kit diagrams; positions are
// traced from those diagrams (Phone 1 and 2 by image tracing, the others by eye), so treat them as schematic, not CAD.
export type Zone = { d: string; w: number }
export type Geo = { zones: Zone[]; deco: string }

const f = (n: number) => +n.toFixed(2)
const pt = (cx: number, cy: number, r: number, deg: number): [number, number] => [cx + r * Math.cos((deg * Math.PI) / 180), cy - r * Math.sin((deg * Math.PI) / 180)]

/** n zones along an arc from a0 to a1 (degrees, counter-clockwise from 3 o'clock), in index order. */
function arc(cx: number, cy: number, r: number, a0: number, a1: number, n: number, w = 3): Zone[] {
  const gap = n > 1 ? Math.abs(a1 - a0) / n * 0.22 : 0
  return Array.from({ length: n }, (_, i) => {
    const s = a0 + ((a1 - a0) * i) / n, e = a0 + ((a1 - a0) * (i + 1)) / n
    const sg = Math.sign(a1 - a0) || 1
    const [x0, y0] = pt(cx, cy, r, s + sg * gap / 2), [x1, y1] = pt(cx, cy, r, e - sg * gap / 2)
    const large = Math.abs(e - s) > 180 ? 1 : 0, sweep = a1 > a0 ? 0 : 1
    return { d: `M${f(x0)} ${f(y0)} A${r} ${r} 0 ${large} ${sweep} ${f(x1)} ${f(y1)}`, w }
  })
}
function line(x0: number, y0: number, x1: number, y1: number, n: number, w = 3): Zone[] {
  return Array.from({ length: n }, (_, i) => {
    const t0 = i / n, t1 = (i + 1) / n, g = n > 1 ? 0.14 / n : 0
    const a = [x0 + (x1 - x0) * (t0 + g), y0 + (y1 - y0) * (t0 + g)], b = [x0 + (x1 - x0) * (t1 - g), y0 + (y1 - y0) * (t1 - g)]
    return { d: `M${f(a[0])} ${f(a[1])} L${f(b[0])} ${f(b[1])}`, w }
  })
}
type Pt = [number, number]
/** Follow a traced centre-line, split into n zones by length (with small gaps), in the order given. */
function poly(p: Pt[], n: number, w = 3): Zone[] {
  const L = [0]
  for (let i = 1; i < p.length; i++) L.push(L[i - 1] + Math.hypot(p[i][0] - p[i - 1][0], p[i][1] - p[i - 1][1]))
  const tot = L[L.length - 1], gap = n > 1 ? (tot / n) * 0.22 : 0
  const at = (s: number): Pt => {
    let i = 1
    while (i < L.length - 1 && L[i] < s) i++
    const k = (s - L[i - 1]) / (L[i] - L[i - 1] || 1)
    return [p[i - 1][0] + (p[i][0] - p[i - 1][0]) * k, p[i - 1][1] + (p[i][1] - p[i - 1][1]) * k]
  }
  return Array.from({ length: n }, (_, z) => {
    const s = (tot * z) / n + gap / 2, e = (tot * (z + 1)) / n - gap / 2
    const q = [at(s), ...p.filter((_, i) => L[i] > s && L[i] < e), at(e)]
    return { d: q.map((v, i) => `${i ? 'L' : 'M'}${f(v[0])} ${f(v[1])}`).join(''), w }
  })
}

const lens = (x: number, y: number, r: number) => `<circle cx="${x}" cy="${y}" r="${r}"/><circle cx="${x}" cy="${y}" r="${r * 0.45}"/>`

// Centre-lines traced from Nothing's official Glyph diagrams (Phone 1 / Phone 2), in this 100x210 box.
const P1_CAM: Pt[] = [[28.9,18.6],[27.9,15.2],[26.9,13.1],[25.3,11.3],[23.4,9.9],[21.8,9.1],[19.9,8.7],[17.5,8.6],[15.2,9.0],[13.5,9.8],[11.6,11.2],[10.0,13.0],[9.0,14.6],[8.3,17.3],[7.9,25.5],[8.2,32.1],[8.2,38.1],[8.7,41.4],[9.8,43.4],[11.3,45.2],[13.6,46.9],[15.4,47.7],[18.2,48.1],[21.1,47.8],[24.1,46.5],[25.9,45.0],[27.4,42.6],[28.4,39.9],[28.6,38.0],[28.6,32.3]]
const P1_RING: Pt[] = [[91.6,70.5],[89.0,67.6],[84.6,63.4],[81.2,60.8],[77.2,58.2],[73.0,56.0],[68.2,53.9],[64.1,52.7],[59.5,51.7],[55.3,51.2],[49.5,51.0],[44.8,51.3],[38.2,52.3],[34.1,53.5],[29.2,55.3],[24.1,57.9],[20.1,60.4],[15.2,64.3],[11.1,68.4],[8.9,72.0],[7.8,75.6],[7.4,82.4],[7.7,94.0],[7.4,108.7],[7.7,130.8],[8.1,133.5],[8.9,136.1],[10.6,138.9],[12.5,141.1],[16.5,144.7],[19.9,147.4],[25.6,150.8],[29.4,152.6],[34.2,154.4],[38.3,155.6],[42.4,156.3],[46.3,156.7],[51.7,156.8],[56.1,156.6],[60.9,155.9],[65.4,154.8],[72.8,152.0],[76.5,150.0],[80.5,147.6],[83.6,145.3],[86.9,142.4],[89.5,139.5],[91.1,137.2],[92.3,134.2],[92.8,130.4],[92.9,104.6]]
const P2_A1: Pt[] = [[31.2,19.6],[29.7,15.4],[28.8,13.8],[27.1,12.1],[24.7,10.6],[22.5,9.9],[19.5,9.8],[17.2,10.3],[15.1,11.3],[13.5,12.4],[12.2,13.9],[11.5,15.1],[10.5,17.7],[10.2,19.6],[10.2,33.7]]
const P2_A2: Pt[] = [[31.7,30.2],[31.0,32.0],[30.8,33.6],[30.8,39.6],[30.4,42.4],[29.7,44.6],[28.0,46.9],[25.4,49.1],[22.7,50.0],[19.8,50.1],[15.1,49.3],[13.2,49.7]]
const P2_C1: Pt[] = [[91.4,73.4],[85.1,66.9],[80.7,63.2],[75.2,59.6],[68.8,56.7],[62.2,54.6],[56.6,53.7],[51.3,53.3],[42.0,53.5]]
const P2_C2: Pt[] = [[30.2,57.0],[22.7,61.3],[18.4,64.3],[14.8,67.5],[10.1,72.3],[8.4,73.6]]
const P2_C4: Pt[] = [[9.0,135.4],[14.5,141.3],[19.2,145.4],[26.0,149.8],[31.0,152.1],[39.1,154.6],[45.6,155.7],[52.4,156.0],[59.2,155.1]]
const P2_C5: Pt[] = [[91.4,135.8],[86.6,141.1],[81.1,145.8],[74.7,149.8],[72.4,150.9],[70.4,151.4]]

const G: Record<string, Geo> = {
  // C1-C20 (0-19) top-left arc, A1-A11 (20-30) right arc top->bottom, B1-B5 (31-35) lower-left arc.
  phone3a: {
    zones: [...arc(54, 46, 40, 168, 122, 20), ...arc(54, 46, 37.5, 14, -18, 11), ...arc(54, 46, 43, 229, 207, 5)],
    deco: `<circle cx="54" cy="46" r="34"/>${lens(46, 37, 6)}${lens(46, 56, 6)}<rect x="56" y="38" width="13" height="18" rx="3"/><circle cx="66" cy="27" r="3"/>`,
  },
  // C1-C24 (0-23) upper-left arc, "middle right" bar (24), "bottom left" arc (25).
  phone2a: {
    zones: [...arc(46, 42, 36, 155, 109, 24), ...line(92.5, 32, 92.5, 58, 1), ...arc(46, 42, 40, 212, 234, 1)],
    deco: `<circle cx="46" cy="42" r="31"/>${lens(38, 42, 6.5)}${lens(56, 42, 6.5)}<circle cx="70" cy="26" r="3"/>`,
  },
  // camera top/bottom (0,1), diagonal (2), battery ring 3-23 (16 top right->left, then 19 top-left, 20 left, 21 bottom-left, 22 bottom-right, 23 right), USB dot 24, USB line 25-32 bottom->top
  phone2: {
    zones: [
      ...poly(P2_A1, 1), ...poly(P2_A2, 1), ...line(86.2, 14.5, 65.7, 36.9, 1),
      ...poly(P2_C1, 16), ...poly(P2_C2, 1), ...line(9.2, 80.3, 9.2, 104.5, 1), ...poly(P2_C4, 1), ...poly(P2_C5, 1), ...line(91.5, 106.3, 91.5, 123, 1),
      ...line(50.2, 196.7, 50.2, 196.8, 1, 3.4), ...line(50.4, 190.6, 50.4, 168.4, 8),
    ],
    deco: `<circle cx="50.2" cy="104.5" r="37.5"/><circle cx="50.2" cy="104.5" r="12.5"/>${lens(20.3, 20.3, 6.5)}${lens(20.7, 39.9, 6.5)}`,
  },
  // camera (0), diagonal (1), battery ring (2), USB line (3), USB dot (4)
  phone1: {
    zones: [
      ...poly(P1_CAM, 1), ...line(86.6, 14, 66.2, 37, 1), ...poly(P1_RING, 1),
      ...line(50.2, 168.6, 50.2, 190.6, 1), ...line(50.3, 198.7, 50.3, 198.8, 1, 3.4),
    ],
    deco: `<circle cx="50.1" cy="103.7" r="38"/><circle cx="50.1" cy="103.7" r="13"/>${lens(18.6, 18.6, 6.5)}${lens(18.6, 38.1, 6.5)}`,
  },
}
G.phone2aplus = G.phone2a

export const GEOMETRY_IDS = Object.keys(G)
export const geometry = (id: string): Geo => G[id] ?? G.phone3a

const NS = 'http://www.w3.org/2000/svg'

export type Phone = { el: SVGSVGElement; set: (level: (zone: number) => number) => void }

/** Phone back with one stroke per zone. set() takes a 0-4 level per zone. */
export function createPhone(id: string): Phone {
  const g = geometry(id)
  const svg = document.createElementNS(NS, 'svg')
  svg.setAttribute('viewBox', '0 0 100 210'); svg.setAttribute('class', 'phone'); svg.setAttribute('role', 'img')
  svg.innerHTML = `<defs><filter id="glow-${id}" x="-30%" y="-30%" width="160%" height="160%"><feGaussianBlur stdDeviation="2.4"/></filter></defs>
    <rect class="body" x="2" y="2" width="96" height="206" rx="15"/><g class="deco">${g.deco}</g><g class="off"></g>
    <g class="glow" filter="url(#glow-${id})"></g><g class="lit"></g>`
  const path = (z: Zone) => { const p = document.createElementNS(NS, 'path'); p.setAttribute('d', z.d); p.setAttribute('stroke-width', String(z.w)); return p }
  const off = svg.querySelector('.off')!, glow = svg.querySelector('.glow')!, lit = svg.querySelector('.lit')!
  g.zones.forEach((z) => { off.append(path(z)); glow.append(path(z)); lit.append(path(z)) })
  const gp = [...glow.children] as SVGPathElement[], lp = [...lit.children] as SVGPathElement[]
  const last: number[] = new Array(g.zones.length).fill(-1)
  return {
    el: svg,
    set(level) {
      for (let i = 0; i < lp.length; i++) {
        const l = level(i); if (l === last[i]) continue
        last[i] = l; const o = l ? 0.28 + l * 0.18 : 0
        lp[i].style.opacity = String(o); gp[i].style.opacity = String(l ? 0.2 + l * 0.2 : 0)
      }
    },
  }
}
