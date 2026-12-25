// Animated dot-matrix backdrop: a quiet grid that sweeps on its own, glows under the pointer and
// pulses with the music while it plays. Reads colours from CSS variables so it follows the theme.
const canvas = document.getElementById('bg') as HTMLCanvasElement
const ctx = canvas.getContext('2d')!
const reduce = matchMedia('(prefers-reduced-motion: reduce)')
const STEP = 24
let W = 0, H = 0, dpr = 1, dot = 'rgba(255,255,255,.12)', hot = '#ffffff', red = '#d71921'
let px = -999, py = -999, level = 0, smooth = 0, raf = 0

export const setLevel = (v: number) => { level = Math.max(0, Math.min(1, v)) }

function colors() {
  const s = getComputedStyle(document.documentElement)
  dot = s.getPropertyValue('--dot').trim() || dot; hot = s.getPropertyValue('--fg').trim() || hot; red = s.getPropertyValue('--red').trim() || red
  if (reduce.matches) draw(0)
}
function size() {
  dpr = Math.min(devicePixelRatio || 1, 2); W = innerWidth; H = innerHeight
  canvas.width = W * dpr; canvas.height = H * dpr; canvas.style.width = W + 'px'; canvas.style.height = H + 'px'
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0); if (reduce.matches) draw(0)
}
function draw(t: number) {
  ctx.clearRect(0, 0, W, H)
  smooth += (level - smooth) * 0.2
  const cols = Math.ceil(W / STEP) + 1, rows = Math.ceil(H / STEP) + 1, sweep = ((t / 7000) % 1.4 - 0.2) * (W + H)
  for (let j = 0; j < rows; j++) for (let i = 0; i < cols; i++) {
    const x = i * STEP + STEP / 2, y = j * STEP + STEP / 2
    // diagonal sweep that passes over the grid every few seconds
    const d = Math.abs(x + y * 0.6 - sweep), band = d < 90 ? 1 - d / 90 : 0
    const dx = x - px, dy = y - py, near = Math.max(0, 1 - Math.hypot(dx, dy) / 150)
    // music pulses outward from the lower centre
    const pulse = smooth > 0.02 ? Math.max(0, 1 - Math.abs(Math.hypot(x - W / 2, y - H) - smooth * Math.min(W, H)) / 60) * smooth : 0
    const a = Math.min(1, band * 0.5 + near * 0.9 + pulse)
    if (a > 0.04) { ctx.fillStyle = pulse > near && pulse > band ? red : hot; ctx.globalAlpha = 0.12 + a * 0.75; ctx.fillRect(x - 1.25, y - 1.25, 2.5, 2.5) }
    else { ctx.fillStyle = dot; ctx.globalAlpha = 1; ctx.fillRect(x - 1, y - 1, 2, 2) }
  }
  ctx.globalAlpha = 1
}
function loop(t: number) { if (!document.hidden) draw(t); raf = requestAnimationFrame(loop) }

addEventListener('resize', size)
addEventListener('pointermove', (e) => { px = e.clientX; py = e.clientY }, { passive: true })
addEventListener('pointerleave', () => { px = py = -999 })
reduce.addEventListener('change', () => { cancelAnimationFrame(raf); if (!reduce.matches) raf = requestAnimationFrame(loop); else draw(0) })
new MutationObserver(colors).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
size(); colors(); if (!reduce.matches) raf = requestAnimationFrame(loop)
