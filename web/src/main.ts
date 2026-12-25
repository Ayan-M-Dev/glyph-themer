import './bg'
import { setLevel } from './bg'
import * as api from './api'
import { buildGrid, stripFill, zoneLevel, type Block, type Grid } from './grid'
import { cutRange, trimTo, totalMs, nextKept, type Range } from './keep'
import { createPhone, type Phone } from './phones'

const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T
const audio = $<HTMLAudioElement>('audio'), tl = $<HTMLCanvasElement>('tl'), zc = $<HTMLCanvasElement>('zc')
const scroller = $('scroller'), content = $('content'), sticky = $('sticky'), hs = $('hs'), he = $('he')
const tctx = tl.getContext('2d')!, zctx = zc.getContext('2d')!
const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches

// timeline layout
const RULER = 26, WAVE = 84, STRIP = 34, GAP = 8, LANE = 20, STEP = 5
const TL_H = RULER + WAVE + 3 * (STRIP + GAP) + 6
const MIN_SEL = 200

type Snap = { keep: Range[]; blocks: Block[] }
let devices: api.Device[] = [], dev: api.Device, devId = localStorage.getItem('phone') || 'phone3a'
let id = '', dur = 0, peaks: number[] = [], blocks: Block[] = [], grid: Grid
let keep: Range[] = [], sel = { s: 0, e: 0 }, selBlock: number | null = null
let undo: Snap[] = [], redo: Snap[] = []
const NO_STRUCT: api.Structure = { analyzer: 'builtin', bpm: 0, beats: [], downbeats: [], sections: [] }
let struct = NO_STRUCT, tempo = 1, extState: api.Analysis['external'] = 'off', clickOn = false
let edited = false, nextId = 1, pps = 40, vw = 300, songTitle = 'Glyph Themer'
const gains: Record<string, number> = { bass: 1, mid: 1, high: 1 }
const muted: Record<string, boolean> = {}
let live: Phone | null = null

const clone = <T,>(x: T): T => JSON.parse(JSON.stringify(x))
const fmt = (ms: number) => { const t = Math.max(0, ms) / 1000; return `${Math.floor(t / 60)}:${(t % 60).toFixed(1).padStart(4, '0')}` }
// PAD: gutter either side of the song so the handles' knobs stay inside the box at 0:00 and at the end
const PAD = 22
const t2x = (t: number) => (t / 1000) * pps + PAD
const x2t = (x: number) => Math.max(0, Math.min(dur, ((x - PAD) / pps) * 1000))
const inSong = (x: number) => x >= PAD && x <= t2x(dur)
const isKept = (t: number) => keep.some((r) => t >= r.startMs && t < r.endMs)
const nameOf = (d: api.Device) => d.name

// ---------- theme + colours ----------
const root = document.documentElement
let C = { fg: '#fff', mut: '#888', line: '#333', off: '#222', red: '#d71921', bg: '#000' }
function readColors() {
  const s = getComputedStyle(root), g = (n: string) => s.getPropertyValue(n).trim()
  C = { fg: g('--fg'), mut: g('--mut'), line: g('--line2'), off: g('--off'), red: g('--red'), bg: g('--bg') }
}
const savedTheme = localStorage.getItem('theme'); if (savedTheme) root.dataset.theme = savedTheme
$('theme').onclick = () => {
  const n = root.dataset.theme === 'light' ? 'dark' : 'light'; root.dataset.theme = n; localStorage.setItem('theme', n)
  ;(document.querySelector('meta[name=theme-color]') as HTMLMetaElement).content = n === 'light' ? '#f3f3f1' : '#000000'
}
new MutationObserver(readColors).observe(root, { attributes: true, attributeFilter: ['data-theme'] }); readColors()

// ---------- ui helpers ----------
let toastTimer = 0
function say(msg: string, err = false) {
  const s = $('status'); clearTimeout(toastTimer); s.hidden = !msg; s.textContent = msg; s.className = err ? 'err' : ''
  s.classList.toggle('top', $('dock').hidden === true)
  if (msg && !err) toastTimer = window.setTimeout(() => (s.hidden = true), 7000)
}
function show(which: 'home' | 'busy' | 'editor') {
  for (const sel of ['#make', '#phones', '.how-it']) (document.querySelector(sel) as HTMLElement).hidden = which !== 'home'
  $('busy').hidden = which !== 'busy'; $('editor').hidden = which !== 'editor'; $('dock').hidden = which !== 'editor'
  if (which !== 'editor') setLevel(0)
}

// ---------- phones: pickers, hero, gallery ----------
const idleLevel = (d: api.Device) => (zone: number, t: number) => {
  const gi = d.groups.findIndex((g) => zone >= g.start && zone < g.start + g.count); if (gi < 0) return 0
  const g = d.groups[gi], i = zone - g.start
  const head = (((t / 1500 + gi * 0.31) % 1.5) / 1.5) * (g.count + 8) - 2
  const dist = head - i
  return dist >= 0 && dist < 4 ? 4 - Math.floor(dist) : 0
}
let heroPhone: Phone | null = null
const galleryPhones: { p: Phone; d: api.Device }[] = []

function renderPickers() {
  const chips = $('pick-hero'); chips.replaceChildren()
  for (const d of devices) {
    const b = document.createElement('button'); b.textContent = d.name.replace('Phone ', ''); b.setAttribute('aria-pressed', String(d.id === devId)); b.title = d.name
    b.onclick = () => selectDevice(d.id); chips.append(b)
  }
  const s = $<HTMLSelectElement>('pick-ed'); s.replaceChildren()
  for (const d of devices) { const o = document.createElement('option'); o.value = d.id; o.textContent = d.name; o.selected = d.id === devId; s.append(o) }
  s.onchange = () => switchEditorDevice(s.value)
  dev = devices.find((d) => d.id === devId) ?? devices[0]
  heroPhone = createPhone(dev.id); $('hero-phone').replaceChildren(heroPhone.el); heroPhone.el.setAttribute('aria-label', `${nameOf(dev)} Glyph layout`)
  $('hero-cap').textContent = `${nameOf(dev)} · ${dev.zones} zones`
  const gal = $('gallery'); gal.replaceChildren(); galleryPhones.length = 0
  for (const d of devices) {
    const c = document.createElement('button'); c.className = 'card'; c.setAttribute('aria-pressed', String(d.id === devId))
    const p = createPhone(d.id); p.el.setAttribute('aria-hidden', 'true')
    const b = document.createElement('b'); b.textContent = d.name; const sm = document.createElement('small'); sm.textContent = `${d.zones} zones`
    c.append(p.el, b, sm); c.onclick = () => { selectDevice(d.id); scrollTo({ top: 0 }) }; gal.append(c); galleryPhones.push({ p, d })
  }
}
function selectDevice(newId: string) { devId = newId; localStorage.setItem('phone', newId); renderPickers() }

// ---------- upload ----------
const fileIn = $<HTMLInputElement>('file'), drop = $('drop')
fileIn.onchange = () => { const f = fileIn.files?.[0]; fileIn.value = ''; if (f) load(f) }
drop.onkeydown = (e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), fileIn.click())
drop.onclick = () => fileIn.click()
;['dragover', 'dragenter'].forEach((n) => drop.addEventListener(n, (e) => { e.preventDefault(); drop.classList.add('over') }))
drop.ondragleave = () => drop.classList.remove('over')
drop.ondrop = (e) => { e.preventDefault(); drop.classList.remove('over'); const f = e.dataTransfer?.files[0]; if (f) load(f) }
addEventListener('dragover', (e) => e.preventDefault()); addEventListener('drop', (e) => e.preventDefault())

async function load(f: File) {
  say('')
  if (f.size > 30 << 20) return say('That file is over 30 MB. Try a smaller one, or trim it first.', true)
  if (f.type && !f.type.startsWith('audio/') && !f.type.startsWith('video/') && f.type !== 'application/ogg') return say("That doesn't look like an audio file.", true)
  show('busy'); audio.pause()
  $('busysub').textContent = `${nameOf(dev)} · splitting bass, mids and highs · finding the beat`
  try {
    const d = await api.analyze(f, devId)
    id = d.id; dur = d.durationMs; peaks = d.peaks; dev = d.device; blocks = d.blocks
    struct = d; tempo = 1; extState = d.external; syncTempoUi(); $<HTMLInputElement>('dens').value = '150'; $('densv').textContent = '150%'
    nextId = Math.max(0, ...blocks.map((b) => b.id)) + 1
    keep = [{ ...d.suggest }]; sel = { s: d.suggest.startMs, e: d.suggest.endMs }
    undo = []; redo = []; edited = false; selBlock = null
    for (const k of Object.keys(gains)) { gains[k] = 1; muted[k] = false }
    audio.src = `/api/audio/${id}`
    songTitle = f.name.replace(/\.[^.]+$/, '')
    $('songname').textContent = songTitle
    updateMeta()
    ;($('pick-ed') as HTMLSelectElement).value = dev.id
    buildLive(); buildGains(); show('editor')
    grid = buildGrid(blocks, dev.zones, dur)
    layout(true); refreshUi()
    $('adv').removeAttribute('open'); $('howto').removeAttribute('open')
    const sl = Math.round((d.suggest.endMs - d.suggest.startMs) / 1000)
    say(d.suggest.endMs - d.suggest.startMs < dur ? `We picked the best ${sl} seconds. Drag the red handles to change it, or tap Full track.` : '')
    scrollTo({ top: 0 })
    if (d.external === 'running') { say('Listening closer: separating drums, bass and vocals and tracking the beat. It takes about as long as the song. The lights update by themselves.'); pollExternal(d.id) }
  } catch (e) { show('home'); say((e as Error).message, true) }
}

function buildLive() {
  live = createPhone(dev.id); $('live-phone').replaceChildren(live.el); live.el.setAttribute('aria-label', `${nameOf(dev)} live preview`)
}
async function switchEditorDevice(newId: string) {
  if (newId === dev.id) return
  if (edited && !confirm('Switching phone rebuilds the lights and drops your manual edits. Continue?')) { ($('pick-ed') as HTMLSelectElement).value = dev.id; return }
  const next = devices.find((d) => d.id === newId); if (!next) return
  try {
    const g = await gen(newId)
    commit(); dev = next; devId = newId; localStorage.setItem('phone', newId); blocks = g.blocks; struct = g; edited = false; selBlock = null
    nextId = Math.max(0, ...blocks.map((b) => b.id)) + 1
    buildLive(); buildGains(); layout(); rebuild(); renderPickers()
    ;($('pick-ed') as HTMLSelectElement).value = dev.id
    say(`Rebuilt for ${nameOf(dev)}.`)
  } catch (e) { say((e as Error).message, true); ($('pick-ed') as HTMLSelectElement).value = dev.id }
}

// ---------- history ----------
const commit = () => { undo.push({ keep: clone(keep), blocks: clone(blocks) }); redo = []; if (undo.length > 100) undo.shift(); refreshUi() }
function restore(s: Snap) { keep = s.keep; blocks = s.blocks; selBlock = null; rebuild() }
$('undo').onclick = () => { const s = undo.pop(); if (!s) return; redo.push({ keep: clone(keep), blocks: clone(blocks) }); restore(s) }
$('redo').onclick = () => { const s = redo.pop(); if (!s) return; undo.push({ keep: clone(keep), blocks: clone(blocks) }); restore(s) }
function rebuild() { grid = buildGrid(blocks, dev.zones, dur); refreshUi() }

// ---------- strips (per band) ----------
const bandName: Record<string, string> = { bass: 'Bass', mid: 'Mids', high: 'Highs' }
const gen = (devId: string, scale = tempo) => api.regenerate(id, devId, effGains(), scale, +$<HTMLInputElement>('dens').value / 100)
const effGains = () => { const e: Record<string, number> = {}; for (const k of Object.keys(gains)) e[k] = muted[k] ? 0 : gains[k]; return e }
let regenTimer = 0
function buildGains() {
  const host = $('gains'); host.replaceChildren()
  for (const band of ['bass', 'mid', 'high']) {
    const strips = dev.groups.filter((g) => g.band === band).map((g) => g.name).join(' · ')
    const wrap = document.createElement('div'); wrap.className = 'gain'
    const lab = document.createElement('label'); const b = document.createElement('b'); b.textContent = bandName[band]; lab.append(b, strips || '—')
    const r = document.createElement('input'); r.type = 'range'; r.min = '0'; r.max = '200'; r.step = '10'; r.value = String(Math.round(gains[band] * 100)); r.setAttribute('aria-label', `${bandName[band]} brightness`)
    const out = document.createElement('output'); out.textContent = r.value + '%'
    const m = document.createElement('button'); m.className = 'btn mute'; m.textContent = muted[band] ? 'Muted' : 'Mute'; m.setAttribute('aria-pressed', String(!!muted[band])); r.disabled = !!muted[band]
    r.oninput = () => { gains[band] = +r.value / 100; out.textContent = r.value + '%'; schedule() }
    m.onclick = () => { muted[band] = !muted[band]; m.setAttribute('aria-pressed', String(muted[band])); m.textContent = muted[band] ? 'Muted' : 'Mute'; r.disabled = muted[band]; schedule() }
    const right = document.createElement('div'); right.className = 'right'; right.append(out, m)
    wrap.append(lab, r, right); host.append(wrap)
  }
}
function schedule() { clearTimeout(regenTimer); regenTimer = window.setTimeout(regen, 350) }
async function regen() {
  if (edited && !confirm('This replaces your manual light edits. You can undo it. Continue?')) { buildGains(); return }
  try {
    const g = await gen(dev.id)
    commit(); blocks = g.blocks; struct = g; edited = false; selBlock = null
    nextId = Math.max(0, ...blocks.map((b) => b.id)) + 1; rebuild()
  } catch (e) { say((e as Error).message, true) }
}
const fade = (inp: string, out: string) => { const i = $<HTMLInputElement>(inp), o = $(out); i.oninput = () => (o.textContent = i.value + ' ms') }
fade('fin', 'finv'); fade('fout', 'foutv')
const lead = () => +$<HTMLInputElement>('lead').value
$<HTMLInputElement>('lead').oninput = () => { $('leadv').textContent = lead() + ' ms' }
$<HTMLInputElement>('dens').oninput = () => { $('densv').textContent = $<HTMLInputElement>('dens').value + '%'; schedule() }

// ---------- analysis upgrade (stems + beat model run in the background) ----------
function updateMeta() {
  const how = extState === 'running' ? ' · listening closer…' : struct.analyzer === 'builtin' ? '' : ' · stems + beat model'
  $('meta').textContent = `${Math.round(struct.bpm)} BPM · ${fmt(dur)} · ${blocks.length} lights${how}`
}
function syncTempoUi() {
  $('tempo-half').setAttribute('aria-pressed', String(tempo === 0.5)); $('tempo-dbl').setAttribute('aria-pressed', String(tempo === 2))
}
async function pollExternal(forId: string) {
  for (let i = 0; i < 360 && forId === id; i++) { // up to ~12 minutes
    await new Promise((r) => setTimeout(r, 2000))
    if (forId !== id) return
    try {
      const st = await api.analysisStatus(forId)
      if (st.state === 'running') continue
      extState = st.state
      if (st.state === 'failed') { updateMeta(); say('The deeper analysis was not available, so these lights use the basic analysis.'); return }
      if (st.state === 'done') {
        const g = await gen(dev.id)
        struct = g
        if (!edited) { commit(); blocks = g.blocks; selBlock = null; nextId = Math.max(0, ...blocks.map((b) => b.id)) + 1; rebuild(); say(`Listened closer: ${Math.round(g.bpm)} BPM, with drums, bass and vocals told apart. Lights rebuilt (Undo brings back the old ones).`) }
        else say(`Listened closer: ${Math.round(g.bpm)} BPM. Your manual edits were kept; move a strip slider to rebuild the lights with it.`)
        updateMeta(); return
      }
      updateMeta(); return
    } catch { /* transient: try again */ }
  }
}
async function setTempo(k: number) {
  const next = tempo === k ? 1 : k
  try {
    const g = await gen(dev.id, next)
    tempo = next; struct = g; syncTempoUi(); updateMeta()
    if (!edited) { blocks = g.blocks; nextId = Math.max(0, ...blocks.map((b) => b.id)) + 1; rebuild() }
  } catch (e) { say((e as Error).message, true) }
}
$('tempo-half').onclick = () => setTempo(0.5); $('tempo-dbl').onclick = () => setTempo(2)
$('click').onclick = () => { clickOn = !clickOn; $('click').setAttribute('aria-pressed', String(clickOn)); if (clickOn) tick1(true) }
let actx: AudioContext | null = null
function tick1(strong: boolean) { // a short metronome blip
  actx ??= new AudioContext(); const o = actx.createOscillator(), g = actx.createGain(), t = actx.currentTime
  o.frequency.value = strong ? 1600 : 1000; g.gain.setValueAtTime(0.2, t); g.gain.exponentialRampToValueAtTime(0.001, t + 0.05)
  o.connect(g).connect(actx.destination); o.start(t); o.stop(t + 0.06)
}
let prevMs = 0
function metronome(ms: number) {
  if (clickOn && ms > prevMs && ms - prevMs < 250) {
    const downs = new Set(struct.downbeats)
    for (const b of struct.beats) if (b > prevMs && b <= ms) tick1(downs.has(b))
  }
  prevMs = ms
}

// ---------- timeline layout ----------
function layout(first = false) {
  if (!dur) return
  vw = scroller.clientWidth
  const minPps = (Math.max(1, vw - 2 * PAD) / dur) * 1000
  if (first) { const span = Math.max(1000, sel.e - sel.s); pps = Math.max(minPps, (vw * 0.88 * 1000) / span) }
  pps = Math.min(Math.max(pps, minPps), 800)
  const dpr = devicePixelRatio || 1, adv = $('adv').hasAttribute('open'), zh = adv ? dev.zones * LANE + 2 : 0
  content.style.width = Math.max(vw, t2x(dur) + PAD) + 'px'
  for (const [c, h] of [[tl, TL_H], [zc, zh]] as const) {
    c.width = vw * dpr; c.height = Math.max(1, h * dpr); c.style.width = vw + 'px'; c.style.height = h + 'px'
    c.getContext('2d')!.setTransform(dpr, 0, 0, dpr, 0, 0)
  }
  zc.hidden = !adv
  sticky.style.width = vw + 'px' // must be the visible width, or it can't stick while content scrolls
  sticky.style.height = TL_H + zh + 'px'; content.style.height = TL_H + zh + 'px'
  placeHandles()
  if (first) scroller.scrollLeft = Math.max(0, t2x(sel.s) - vw * 0.06)
}
function placeHandles() {
  hs.style.left = t2x(sel.s) + 'px'; he.style.left = t2x(sel.e) + 'px'
  hs.setAttribute('aria-valuenow', String(Math.round(sel.s))); he.setAttribute('aria-valuenow', String(Math.round(sel.e)))
  hs.setAttribute('aria-valuetext', fmt(sel.s)); he.setAttribute('aria-valuetext', fmt(sel.e))
  $('selinfo').textContent = `Selection ${fmt(sel.s)} → ${fmt(sel.e)} · ${((sel.e - sel.s) / 1000).toFixed(1)}s`
}
function zoom(f: number) { const centre = x2t(scroller.scrollLeft + vw / 2); pps *= f; layout(); scroller.scrollLeft = t2x(centre) - vw / 2 }
$('zoomin').onclick = () => zoom(1.5); $('zoomout').onclick = () => zoom(1 / 1.5)
$('fit').onclick = () => { pps = 0; layout(); scroller.scrollLeft = 0 }
new ResizeObserver(() => {
  if (!dur || scroller.clientWidth === vw) return
  const centre = x2t(scroller.scrollLeft + vw / 2) // keep the same moment centred through a resize
  layout(); scroller.scrollLeft = t2x(centre) - scroller.clientWidth / 2
}).observe(scroller)
$('adv').addEventListener('toggle', () => layout())

function dragHandle(el: HTMLElement, which: 's' | 'e') {
  const set = (t: number) => {
    t = Math.round(Math.max(0, Math.min(dur, t)))
    if (which === 's') sel.s = Math.min(t, sel.e - MIN_SEL); else sel.e = Math.max(t, sel.s + MIN_SEL)
    sel.s = Math.max(0, sel.s); sel.e = Math.min(dur, sel.e); placeHandles()
  }
  el.onpointerdown = (ev) => {
    ev.preventDefault(); el.setPointerCapture(ev.pointerId)
    el.onpointermove = (m) => {
      const r = scroller.getBoundingClientRect() // nudge the view along when dragging toward an edge
      if (m.clientX > r.right - 24) scroller.scrollLeft += 14; else if (m.clientX < r.left + 24) scroller.scrollLeft -= 14
      set(x2t(m.clientX - content.getBoundingClientRect().left))
    }
    el.onpointerup = el.onpointercancel = () => { el.onpointermove = null }
  }
  el.onkeydown = (e) => {
    const step = e.shiftKey ? 1000 : 100, cur = which === 's' ? sel.s : sel.e
    if (e.key === 'ArrowLeft') { e.preventDefault(); set(cur - step) } else if (e.key === 'ArrowRight') { e.preventDefault(); set(cur + step) }
  }
}
dragHandle(hs, 's'); dragHandle(he, 'e')

$('trim').onclick = () => { const k = trimTo(keep, sel.s, sel.e); if (!k.length) return say('Your selection is in a cut-out area. Tap Full track first.', true); commit(); keep = k; say(''); refreshUi() }
$('cut').onclick = () => {
  const k = cutRange(keep, sel.s, sel.e)
  if (!k.length) return say('That would remove everything. Select a smaller part.', true)
  commit(); keep = k; sel = { s: sel.s, e: Math.min(dur, sel.s + 2000) }; say(''); placeHandles(); refreshUi()
}
$('full').onclick = () => {
  commit(); keep = [{ startMs: 0, endMs: dur }]; sel = { s: 0, e: dur }
  audio.currentTime = 0 // whole song means play from 0:00
  pps = 0; layout(); scroller.scrollLeft = 0; say(''); refreshUi()
}

// ---------- timeline interaction ----------
tl.onpointerup = (ev) => { if (ev.pointerType !== 'mouse' || ev.button === 0) audio.currentTime = x2t(ev.clientX - tl.getBoundingClientRect().left + scroller.scrollLeft) / 1000 }
type Drag = { b: Block; t0: number; s0: number; e0: number; mode: 'move' | 'size'; moved: boolean } | null
let drag: Drag = null, down: { x: number; y: number; hit?: Block; t: number; zone: number } | null = null
const zonePos = (ev: PointerEvent) => {
  const r = zc.getBoundingClientRect(), x = ev.clientX - r.left, y = ev.clientY - r.top
  const t = x2t(x + scroller.scrollLeft), zone = Math.max(0, Math.min(dev.zones - 1, Math.floor(y / LANE)))
  const slack = (10 / pps) * 1000
  return { x, y, t, zone, hit: blocks.find((b) => zone >= b.zone && zone < b.zone + (b.span ?? 1) && t >= b.startMs - slack && t <= b.endMs + slack) }
}
zc.onpointerdown = (ev) => {
  const p = zonePos(ev), mouse = ev.pointerType === 'mouse'
  down = { x: p.x, y: p.y, hit: p.hit, t: p.t, zone: p.zone }
  if (mouse && p.hit) {
    selBlock = p.hit.id
    drag = { moved: false, b: p.hit, t0: p.t, s0: p.hit.startMs, e0: p.hit.endMs, mode: Math.abs(p.x + scroller.scrollLeft - t2x(p.hit.endMs)) < 9 ? 'size' : 'move' }
    zc.setPointerCapture(ev.pointerId); refreshUi()
  }
}
zc.onpointermove = (ev) => {
  if (drag) {
    const p = zonePos(ev), len = drag.e0 - drag.s0
    if (!drag.moved) { drag.moved = true; commit(); edited = true } // only a real drag is an edit (a plain click just selects)
    if (drag.mode === 'move') { const s = Math.max(0, Math.min(dur - len, drag.s0 + p.t - drag.t0)); drag.b.startMs = Math.round(s); drag.b.endMs = Math.round(s + len) }
    else drag.b.endMs = Math.round(Math.max(drag.b.startMs + 30, Math.min(dur, p.t)))
    grid = buildGrid(blocks, dev.zones, dur)
  } else if (ev.pointerType === 'mouse') { const p = zonePos(ev); zc.style.cursor = p.hit ? (Math.abs(p.x + scroller.scrollLeft - t2x(p.hit.endMs)) < 9 ? 'ew-resize' : 'grab') : 'copy' }
}
zc.onpointerup = (ev) => {
  const d = down; down = null
  if (drag) { drag = null; refreshUi(); return }
  const r = zc.getBoundingClientRect()
  if (!d || Math.hypot(ev.clientX - r.left - d.x, ev.clientY - r.top - d.y) > 8) return
  if (d.hit) selBlock = d.hit.id
  else {
    commit(); edited = true
    const b = { id: nextId++, zone: d.zone, startMs: Math.round(d.t), endMs: Math.round(Math.min(dur, d.t + 300)), level: 4 }
    blocks.push(b); selBlock = b.id; grid = buildGrid(blocks, dev.zones, dur)
  }
  refreshUi()
}
const withBlock = (f: (b: Block) => void) => {
  const b = blocks.find((x) => x.id === selBlock); if (!b) return
  commit(); edited = true; f(b); b.startMs = Math.max(0, b.startMs); b.endMs = Math.min(dur, Math.max(b.startMs + 30, b.endMs))
  grid = buildGrid(blocks, dev.zones, dur); refreshUi()
}
$('levels').onclick = (e) => { const l = (e.target as HTMLElement).dataset.l; if (l) withBlock((b) => (b.level = +l)) }
$('bleft').onclick = () => withBlock((b) => { b.startMs -= 100; b.endMs -= 100 })
$('bright').onclick = () => withBlock((b) => { b.startMs += 100; b.endMs += 100 })
$('bshort').onclick = () => withBlock((b) => (b.endMs -= 100))
$('blong').onclick = () => withBlock((b) => (b.endMs += 100))
$('bdel').onclick = () => { commit(); edited = true; blocks = blocks.filter((b) => b.id !== selBlock); selBlock = null; grid = buildGrid(blocks, dev.zones, dur); refreshUi() }
addEventListener('keydown', (e) => {
  const tag = (e.target as HTMLElement).tagName
  if (!dur || $('editor').hidden || tag === 'INPUT' || tag === 'BUTTON' || tag === 'SELECT' || (e.target as HTMLElement).getAttribute('role') === 'slider') return
  if (e.code === 'Space') { e.preventDefault(); toggle() }
  else if (selBlock !== null && (e.key === 'Delete' || e.key === 'Backspace')) $('bdel').click()
  else if (selBlock !== null && /^[1-4]$/.test(e.key)) withBlock((b) => (b.level = +e.key))
})

// ---------- playback ----------
function toggle() {
  if (audio.paused) {
    const n = nextKept(keep, audio.currentTime * 1000)
    audio.currentTime = (n ?? keep[0]?.startMs ?? 0) / 1000
    audio.play().catch(() => say('Your browser blocked audio. Tap Play again.', true))
  } else audio.pause()
}
$('play').onclick = toggle
audio.onerror = () => say("This browser can't play that file for preview. You can still edit and export.", true)
const outPos = (t: number) => { let a = 0; for (const r of keep) { if (t >= r.endMs) a += r.endMs - r.startMs; else if (t >= r.startMs) return a + t - r.startMs; else break } return a }

// ---------- export ----------
$('export').onclick = async () => {
  if (extState === 'running' && !confirm('Still listening closer (about 45 s). Exporting now uses the basic analysis, whose tempo is often wrong. Export anyway?')) return
  const btn = $<HTMLButtonElement>('export'); if (btn.disabled) return
  if (!keep.length) return say('Nothing to export.', true)
  btn.disabled = true; btn.textContent = 'Exporting…'; say('')
  try {
    const blob = await api.exportOgg({ id, device: dev.id, title: songTitle, keep, blocks, fadeInMs: +$<HTMLInputElement>('fin').value, fadeOutMs: +$<HTMLInputElement>('fout').value, leadMs: lead() })
    const a = document.createElement('a'); a.href = URL.createObjectURL(blob)
    a.download = songTitle.slice(0, 40).replace(/[^\w.-]+/g, '_') + '_glyph.ogg'
    document.body.append(a); a.click(); a.remove(); setTimeout(() => URL.revokeObjectURL(a.href), 4000)
    say(`Exported for ${nameOf(dev)}. Open Glyph Composer → Library to find it.`)
    $('howto').setAttribute('open', '')
  } catch (e) { say((e as Error).message, true) }
  btn.disabled = false; btn.textContent = 'Export .ogg'
}

// ---------- drawing ----------
function refreshUi() {
  const tot = totalMs(keep), c = $('lenchip')
  c.textContent = `${(tot / 1000).toFixed(1)}s ringtone`; c.className = 'chip ' + (tot > 30000 ? 'warn' : 'ok')
  c.title = tot > 30000 ? 'Long for a ringtone. Glyph Composer compositions are short; consider trimming.' : ''
  $('tot').textContent = '/ ' + fmt(tot)
  ;($('undo') as HTMLButtonElement).disabled = !undo.length; ($('redo') as HTMLButtonElement).disabled = !redo.length
  $('blockbar').hidden = selBlock === null
  const cur = blocks.find((b) => b.id === selBlock)
  document.querySelectorAll<HTMLElement>('#levels button').forEach((b) => b.classList.toggle('on', !!cur && +b.dataset.l! === cur.level))
}

function drawTimeline(t: number) {
  const off = scroller.scrollLeft, c = tctx
  c.clearRect(0, 0, vw, TL_H)
  // ruler
  const steps = [0.5, 1, 2, 5, 10, 15, 30, 60], step = steps.find((s) => s * pps >= 80) ?? 60
  c.font = '10px "Space Mono", monospace'; c.fillStyle = C.mut; c.strokeStyle = C.line; c.lineWidth = 1
  for (let s = Math.max(0, Math.floor((off - PAD) / pps / step) * step); s * 1000 <= dur && t2x(s * 1000) - off < vw; s += step) {
    const x = Math.round(t2x(s * 1000) - off) + 0.5
    c.beginPath(); c.moveTo(x, RULER - 8); c.lineTo(x, RULER - 2); c.stroke(); c.fillText(fmt(s * 1000).replace(/\.0$/, ''), x + 4, 12)
  }
  // beat grid and song sections
  for (const b of struct.beats) { const x = t2x(b) - off; if (x >= 0 && x < vw) { c.fillStyle = C.line; c.fillRect(Math.round(x), RULER - 6, 1, 6) } }
  for (const b of struct.downbeats) { const x = t2x(b) - off; if (x >= 0 && x < vw) { c.fillStyle = C.red; c.fillRect(Math.round(x), RULER - 11, 2, 11); c.globalAlpha = 0.12; c.fillRect(Math.round(x), RULER, 1, WAVE); c.globalAlpha = 1 } }
  c.setLineDash([3, 3]); c.strokeStyle = C.mut; c.fillStyle = C.mut
  struct.sections.forEach((s, i) => {
    const x = t2x(s.startMs) - off
    if (i > 0 && x >= 0 && x < vw) { c.beginPath(); c.moveTo(Math.round(x) + 0.5, RULER); c.lineTo(Math.round(x) + 0.5, TL_H); c.stroke() }
    if (x + 40 >= 0 && x < vw) c.fillText(String.fromCharCode(65 + (s.repeat % 26)), Math.max(x, 0) + 4, RULER + 11)
  })
  c.setLineDash([])
  // waveform as a dot-matrix column chart
  const n = peaks.length, mid = RULER + WAVE / 2, kept = new Path2D(), cut = new Path2D()
  for (let x = 2; x < vw; x += STEP) {
    if (!inSong(x + off)) continue
    const tm = x2t(x + off), p = peaks[Math.min(n - 1, Math.floor((tm / dur) * n))] ?? 0
    const k = Math.round(p * (WAVE / 2 - 5) / STEP), path = isKept(tm) ? kept : cut
    for (let d = -k; d <= k; d++) { path.moveTo(x + 1.6, mid + d * STEP); path.arc(x, mid + d * STEP, 1.6, 0, 7) }
  }
  c.fillStyle = C.line; c.fill(cut); c.fillStyle = C.fg; c.fill(kept)
  // strip rows: faint matrix + lit dots
  dev.groups; const rows = Math.floor(STRIP / STEP)
  const bandsDone: Record<string, number> = {}
  dev.groups.forEach((g) => (bandsDone[g.band] = (bandsDone[g.band] ?? 0) + 1))
  // one row per band: average fill across that band's strips
  ;(['bass', 'mid', 'high'] as const).forEach((band, i) => {
    const y = RULER + WAVE + GAP + i * (STRIP + GAP), grps = dev.groups.filter((g) => g.band === band)
    const faint = new Path2D(), lit = new Path2D()
    for (let x = 2; x < vw; x += STEP) {
      if (!inSong(x + off)) continue
      const tm = x2t(x + off), on = isKept(tm)
      let f = 0; if (on && grps.length) { for (const g of grps) f = Math.max(f, stripFill(grid, g, tm)) }
      const lights = Math.ceil(f * rows - 1e-6)
      for (let r = 0; r < rows; r++) {
        const yy = y + STRIP - STEP / 2 - r * STEP, path = r < lights ? lit : faint
        path.moveTo(x + 1.5, yy); path.arc(x, yy, 1.5, 0, 7)
      }
    }
    c.fillStyle = C.off; c.fill(faint); c.fillStyle = C.fg; c.fill(lit)
    c.fillStyle = C.mut; c.font = '10px "Space Mono", monospace'; c.fillText(bandName[band].toUpperCase(), 6, y + 10)
  })
  // dim cut areas, tint the selection, draw the playhead
  c.fillStyle = C.bg; c.globalAlpha = 0.6; let last = 0
  for (const r of [...keep, { startMs: dur, endMs: dur }]) { if (r.startMs > last) c.fillRect(t2x(last) - off, RULER, t2x(r.startMs) - t2x(last), TL_H - RULER); last = r.endMs }
  c.globalAlpha = 0.1; c.fillStyle = C.red; c.fillRect(t2x(sel.s) - off, RULER, t2x(sel.e) - t2x(sel.s), TL_H - RULER); c.globalAlpha = 1
  c.fillStyle = C.red; c.fillRect(t2x(t) - off - 1, 0, 2, TL_H)
}

function drawZones(t: number) {
  if (zc.hidden) return
  const off = scroller.scrollLeft, c = zctx; c.clearRect(0, 0, vw, dev.zones * LANE + 2)
  c.font = '10px "Space Mono", monospace'
  dev.groups.forEach((g) => {
    for (let i = 0; i < g.count; i++) { c.fillStyle = i % 2 ? 'rgba(128,128,128,.05)' : 'rgba(128,128,128,.1)'; c.fillRect(0, (g.start + i) * LANE, vw, LANE) }
    c.fillStyle = C.line; c.fillRect(0, g.start * LANE, vw, 1)
    c.fillStyle = C.mut; c.fillText(`${g.label ?? ''} ${g.name}`.trim(), 6, g.start * LANE + 13)
  })
  for (const b of blocks) {
    const x = t2x(b.startMs) - off, w = Math.max(3, t2x(b.endMs) - t2x(b.startMs)); if (x > vw || x + w < 0) continue
    const y = b.zone * LANE, h = (b.span ?? 1) * LANE - 6
    c.globalAlpha = 0.25 + b.level * 0.19; c.fillStyle = C.fg
    if (b.curve === 'fade' || b.curve === 'sweep') { const gr = c.createLinearGradient(x, 0, x + w, 0); gr.addColorStop(0, C.fg); gr.addColorStop(1, 'rgba(128,128,128,.12)'); c.fillStyle = gr }
    c.beginPath(); c.roundRect(x, y + 3, w, h, 3); c.fill(); c.globalAlpha = 1
    if (b.id === selBlock) { c.strokeStyle = C.red; c.lineWidth = 2; c.beginPath(); c.roundRect(x, y + 3, w, h, 3); c.stroke() }
  }
  c.fillStyle = C.bg; c.globalAlpha = 0.6; let last = 0
  for (const r of [...keep, { startMs: dur, endMs: dur }]) { if (r.startMs > last) c.fillRect(t2x(last) - off, 0, t2x(r.startMs) - t2x(last), dev.zones * LANE); last = r.endMs }
  c.globalAlpha = 1; c.fillStyle = C.red; c.fillRect(t2x(t) - off - 1, 0, 2, dev.zones * LANE)
}

let wasPlaying = false, lastIdle = 0
function tick(now: number) {
  const editing = dur && !$('editor').hidden
  if (editing) {
    if (!audio.paused) {
      const ms = audio.currentTime * 1000, n = nextKept(keep, ms)
      if (n === null) { audio.pause(); audio.currentTime = (keep[0]?.startMs ?? 0) / 1000 }
      else if (n !== ms) audio.currentTime = n / 1000
      const x = t2x(ms) - scroller.scrollLeft
      if (x > vw - 24 || x < 0) scroller.scrollLeft = t2x(ms) - vw * 0.2
    }
    const t = audio.currentTime * 1000, on = isKept(t)
    if (audio.paused) prevMs = t; else metronome(t)
    if (audio.paused === wasPlaying) {
      wasPlaying = !audio.paused
      $('play').setAttribute('aria-label', audio.paused ? 'Play' : 'Pause')
      $('playicon').setAttribute('d', audio.paused ? 'M8 5v14l11-7z' : 'M7 5h4v14H7zM13 5h4v14h-4z')
    }
    $('cur').textContent = fmt(outPos(t))
    const tp = t + lead() // lights are drawn a little ahead of the sound, like the export
    live?.set((z) => (on ? zoneLevel(grid, z, tp) : 0))
    // let the page background breathe with the music
    let lvl = 0; if (!audio.paused && on) { for (const g of dev.groups) lvl += stripFill(grid, g, tp); lvl /= dev.groups.length }
    setLevel(lvl)
    drawTimeline(t); drawZones(tp)
  } else if (!reduce && now - lastIdle > 33 && !document.hidden) {
    lastIdle = now
    if (heroPhone && !$('make').hidden) { const f = idleLevel(dev); heroPhone.set((z) => f(z, now)) }
    if (!$('phones').hidden) for (const { p, d } of galleryPhones) { const f = idleLevel(d); p.set((z) => f(z, now + z * 0)) }
  }
  requestAnimationFrame(tick)
}

// ---------- boot ----------
;(async () => {
  try {
    devices = await api.devices()
    if (!devices.some((d) => d.id === devId)) devId = devices[0].id
    renderPickers()
    if (reduce) (heroPhone as Phone | null)?.set((z) => idleLevel(dev)(z, 600))
  } catch (e) { say((e as Error).message, true) }
  requestAnimationFrame(tick)
})()
show('home')
