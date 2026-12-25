# Glyph Themer: Product & Technical Spec (v0.3)

> **v0.3 corrections (supersede anything below that disagrees).** Verified against Nothing's Glyph Developer Kit and two community tools:
> - Phone (3a)/(3a) Pro has **36 zones**: C1-C20 = 0-19 (top-left arc), A1-A11 = 20-30 (right arc, top to bottom), B1-B5 = 31-35 (lower-left arc). The 26 / 8-10-8 layout in §12 was wrong.
> - Ringtone audio must be **Ogg Opus** (not Vorbis). Required tags: `TITLE, ALBUM, AUTHOR, COMPOSER, CUSTOM1, CUSTOM2`. `AUTHOR` = CSV (one row per 60fps frame, every value followed by a comma, CRLF) -> zlib best -> unpadded base64. `CUSTOM1` = `ms-id,` timeline dots, same encoding. `COMPOSER` = `v1-<Codename> Glyph Composer`, `CUSTOM2` = `<zones>cols`. Per-phone values live in `internal/glyph/devices.go`.
> - Supported phones: (1) 5 zones, (2) 33, (2a)/(2a) Plus 26, (3a)/(3a) Pro 36. Phone (3), (4a), (4a) Pro are not supported by Glyph Composer, so they're out of scope.
> - Sources: github.com/Nothing-Developer-Programme/Glyph-Developer-Kit, github.com/SebiAi/custom-nothing-glyph-tools (docs/9_Technical Details.md), github.com/Mauray-Jain/glyp (export code, tested on Nothing OS Nov 2026). Nothing publishes no Glyph Composer source repo; the app is closed.
> - Still unverified: that *our* files import on a physical phone. They satisfy every documented rule (see tests), but nobody has opened one on hardware yet.

# Glyph Themer: Product & Technical Spec (v0.2)

> **v0.2 supersedes v0.1 where they conflict.** Read §12 first: local-first, Go backend, Phone (3a) Pro as first target, audio editor, ML analysis.

Drop any audio → analyse it → auto-generate a Nothing Glyph ringtone (`.ogg`) → import into Nothing's Glyph Composer. Optional "Auto-mix" re-themes the track to be more "Nothing".

> **Verification status.** Facts marked ⚠️ come from community sources or conflicting pages and must be confirmed on a real device or Nothing's official site before build. Nothing has **no official docs for the `.ogg` Glyph format**; it is reverse-engineered.

---

## 1. Nothing phones and their Glyph hardware

| Phone | Year | Glyph hardware | SDK device ID | Composer-compatible |
|---|---|---|---|---|
| Phone (1) | 2022 | Rear Glyph Interface: 5 zones, 15 addressable segments ⚠️ | `20111` | Yes |
| Phone (2) | 2023 | Rear Glyph Interface: 33 individually addressable LEDs/zones | `22111` | Yes |
| Phone (2a) | 2024 | Smaller Glyph: 3 zones, 26 LED indices (0–25) ⚠️ | `23111` | Yes |
| Phone (2a) Plus | 2024 | Same layout as 2a | `23113` | Yes |
| Phone (3a) / (3a) Pro | 2025 | 3 LED strips; **26 addressable zones** per GSMArena/T3, **36** per a Nothing Community teardown ⚠️ | `24111` | **First target.** Format unverified ⚠️ |
| Phone (3a) Lite | 2025 | Single Glyph light (lower right) ⚠️ | n/a | Unconfirmed ⚠️ |
| Phone (3) | 2025 | **Glyph Matrix**: 25×25 round micro-LED | `23112` (matrix SDK) | Matrix path, differs ⚠️ |
| Phone (4a) | Mar 2026 | Glyph **Bar**: 63 mini-LEDs ⚠️ | `25111` | Unconfirmed ⚠️ |
| Phone (4a) Pro | Mar 2026 | Glyph Matrix, 137 LEDs ⚠️ | matrix SDK | Matrix path ⚠️ |
| Phone (4b) | Jul 2026 ⚠️ | Listed in Glyph SDK, hardware not confirmed | `25131` | Unconfirmed ⚠️ |
| CMF Phone 1 / 2 Pro | n/a | No Glyph, excluded | n/a | No |

**Rule:** don't hard-code this table. Ship it as `devices.json` (id, zone count, LED map, frame rate, status: `verified | experimental`). New phones then need data, not code.

**v1 targets:** Phone (1), (2), (2a)/(2a) Plus. These are the ones community tools have proven. (3a), (3), (4a), (4b) ship as "experimental" once someone with the device validates the format.

## 2. What "Glyph" consists of

1. **Zones/LEDs.** Fixed per device. Phone (2) has 33 addressable zones (camera ring, diagonal strip, battery bar, USB line, etc.).
2. **Brightness per zone per frame.** Levels 0–4095 in the SDK ⚠️; ringtone files use a CSV of per-frame values.
3. **Glyph Composer (Nothing's app).** Pads for tones (drum/bass/synth-style sounds, 5 tone families ⚠️). Up to ~10 s composition. Each pad triggers sound plus a light sequence. Exports a ringtone.
4. **Glyph Interface uses.** Ringtone patterns per contact, notification lights, Glyph Timer, Glyph Torch, Glyph Progress (e.g. Uber/delivery), Flip-to-Glyph, Essential-notification lights, music visualiser, camera countdown.
5. **Glyph SDK (for apps).** Two kits, don't mix them up:
   - [Glyph Developer Kit](https://github.com/Nothing-Developer-Programme/Glyph-Developer-Kit): Phone (1)–(4b) strip/bar. Needs a `NothingKey` meta-data, but **the key requirement is removed on Android 16+**. Use `test` while debugging.
   - [GlyphMatrix Developer Kit](https://github.com/Nothing-Developer-Programme/GlyphMatrix-Developer-Kit): Phone (3) / (4a) Pro. No API key.
   - Both are Android, on-device. **Neither is needed to make ringtone files.**

## 3. About the "API key"

Two unrelated things. Separate them:

| | Needed? | Notes |
|---|---|---|
| **Nothing's SDK key** | **No** for the website | Only for an on-device Android app driving LEDs live. Not needed for `.ogg` export. |
| **Glyph Themer API key** | Optional, **v2** | Our own public API for devs to call `POST /v1/generate`. Per-user key, rate-limited. Skip in v1. |

**Decision:** v1 has no API and no keys. Everything runs in the browser. Add the hosted API only if people ask to automate it.

## 4. The "AI": what it actually is

The core is **signal processing, not an LLM**. It's deterministic, fast, free to run, and works offline in the browser. An LLM is optional polish.

### 4.1 Analysis pipeline (client-side)

1. **Decode**: Web Audio `decodeAudioData`: mp3, wav, ogg, m4a, flac → mono 44.1 kHz PCM. Trim/select a window (default: best 10–30 s, see 4.3).
2. **Features** (Essentia.js, or Meyda as a lighter fallback):
   - Tempo (BPM) + beat/downbeat grid
   - Onsets (transients)
   - Band energy: sub-bass (20–60 Hz), bass (60–250), low-mid, mid, high-mid, treble (6 kHz+)
   - Percussive/harmonic split (HPSS)
   - Spectral centroid/flux, RMS loudness envelope
   - Optional: key/chroma for melody-following
3. **Segmentation**: intro / build / drop / break, using self-similarity on novelty. Drives intensity arcs.
4. **Instrument-role guess**: kick (sub-bass onsets), snare/clap (broadband mid onset), hat (high-band onset), bass line, lead. Heuristic classifiers first. A small ONNX model later if heuristics prove weak.

### 4.2 Glyph mapping engine

Input: feature tracks + `device` + `theme`. Output: `frames[t][zone] = brightness`.

- **Role → zone map per device** (in `devices.json`), e.g. on Phone (2): kick → big camera ring + battery bar, snare → diagonal strip, hats → USB dot, bass → full strip pulse, lead → sweeping chase across the zones.
- **Envelopes** per hit: attack/decay/curve set by the theme.
- **Themes** (presets, just parameter sets): `Minimal` (sparse, dot-matrix feel), `Pulse` (beat-locked), `Chase` (sweeps), `Strobe`, `Breathe`, `Nothing-OS` (monospace/dot-y, quantised to a few levels).
- **Constraints:** cap simultaneous-on zones (battery/heat), min on-time so LEDs are visible, no full-strobe above ~3 Hz by default (photosensitivity warning toggle).
- **Frame rate:** 60 fps (16.666 ms/frame) per the community-reverse-engineered format ⚠️.

### 4.3 Auto-mix (the "make it more Nothing" part)

Audio-side, not just lights. All optional, previewable, and non-destructive:

- Auto-pick the best 10–30 s loop (chorus/drop) and crossfade-loop it
- Beat-aligned **stinger layer**: drum-machine/dot-matrix style clicks, synth blips, and a sub-bass hit on downbeats, synthesised with Web Audio (no copyrighted samples)
- Light "Nothing-ify" chain: bitcrush, tight low-pass, transient emphasis, loudness normalise to ringtone-safe level
- Intensity slider (0 = untouched audio, 100 = heavy remix)
- Optional stem-based remix (v2: Demucs ONNX/WebGPU or a server worker)

### 4.4 Optional LLM layer (v2)

Prompt like "dark, slow, techno" → picks theme and parameters as JSON. Use an LLM with a strict JSON schema. Send **text only, never the user's audio**.

## 5. Output format: `.ogg` Glyph ringtone ⚠️

Community-reverse-engineered, unofficial:

- Container: **Ogg Vorbis** audio (the ringtone itself).
- Light data stored in **Vorbis comment tags**. The `AUTHOR` tag holds `base64( zlib( CSV ) )`, where the CSV is 1 row per frame at 16.666 ms and one column per zone (33 columns on Phone (2)). Other tags in use: `COMPOSER`, `ALBUM`, `CUSTOM1`, `CUSTOM2`. These carry device/version metadata, and exact values differ per device ⚠️.
- Import path on phone: copy to `Ringtones/Compositions/`, or in Composer: Library → ⋮ → Import. Then set as the ringtone.

**First task before anything else (spike, ~1 day):** export a known Composer ringtone from a real Phone (2) and (1)/(2a) if available, dump the tags with `ffprobe`/`vorbiscomment`, decode the `AUTHOR` payload, and write a round-trip test (decode → re-encode → phone plays it). Reference implementations to read: [better-nothing-glyph-composer](https://github.com/Krishnagopal-Sinha/better-nothing-glyph-composer), [GlyphBeat Studio](https://github.com/AntifrizRr/GlyphBeatStudio), GlyphDJ. If the format can't be reproduced reliably, the whole product slips. Everything else is straightforward.

Encoding in browser: `ffmpeg.wasm` (libvorbis + metadata) or `vorbis-encoder-js` plus a tiny Ogg tag writer. `pako` for zlib. Pick whichever passes the phone round-trip test.

## 6. Product / UX

**Pages:** one page is enough for v1.

1. **Landing + tool (single page):** drop zone → device picker (Phone 1/2/2a…) → theme chips → Auto-mix slider → **Generate**.
2. **Preview:** waveform with coloured glyph timeline, plus an animated phone render (SVG per device, from `devices.json`) playing audio in sync. Scrub, loop.
3. **Light editor (light):** reuse the timeline-block idea from better-nothing-glyph-composer: drag/trim blocks, per-zone mute. Only if time allows. v1 can just offer re-roll with a seed.
4. **Export:** Download `name_glyph.ogg` + "how to install on your phone" (3 steps, device-specific, with screenshots).
5. **Supported-phones page:** the table from §1, auto-rendered from `devices.json`.

**Core flow:** drop file → <3 s analysis for a 30 s clip → preview → download.

**Design:** black/white/red, dot-matrix type (Nothing's ndot-style; use an open dot-matrix font, not Nothing's proprietary one), monospace labels, lots of space. Mobile-first, since users are on their phones.

**Accessibility:** photosensitivity warning and a "reduce strobing" default, keyboard-operable timeline, reduced-motion respects `prefers-reduced-motion` for the phone animation.

## 7. Architecture

```
Browser (everything in v1)
 ├─ UI: Vite + React + TS (or plain Svelte; framework is not the point)
 ├─ audio/   decode, features (Essentia.js WASM in a Web Worker)
 ├─ mapper/  features + devices.json + theme → frames[]
 ├─ mix/     Web Audio OfflineAudioContext render for auto-mix
 ├─ export/  frames → CSV → zlib → base64 → Vorbis tags + ogg encode
 └─ static hosting (Cloudflare Pages / Vercel). No backend. No uploads.
```

- **Privacy by design:** audio never leaves the device. This also sidesteps most copyright/storage liability for user-supplied songs. Say so on the page.
- **No database, no auth in v1.**
- Optional analytics: PostHog (page events only, no audio, no file names).

**v2 backend (only if needed):** `POST /v1/generate` (audio URL or upload + device + theme → ogg), API keys, rate limits, queue worker for heavy stem separation. Not before.

## 8. Data model

`devices.json` entry:
```json
{
  "id": "22111", "name": "Phone (2)", "status": "verified",
  "zones": 33, "fps": 60,
  "roles": { "kick": [..], "snare": [..], "hat": [..], "bass": [..], "lead": [..] },
  "svg": "phone2.svg", "tags": { "...": "..." }
}
```
`themes.json`: `{ name, envelopes, maxActiveZones, strobeCapHz, levels }`.

## 9. Risks

| Risk | Impact | Mitigation |
|---|---|---|
| Unofficial `.ogg` format changes with Nothing OS | Exports stop importing | Version-tag exports, keep test files per OS version, quick-patch via static deploy |
| Per-device tag/zone differences | Wrong lights | `devices.json` + `experimental` badge until validated on hardware |
| Phone (3)/(4a) Pro matrix path isn't the same format | No support there | Out of v1. Research a separate path. |
| Copyright on user songs | Legal | Client-side only, no storage, ToS line, ringtone-length only |
| Auto-mix output sounds bad | Bad first impression | Default intensity low, A/B toggle, synthesised layers only |
| Photosensitivity | Safety | Strobe cap and warning |
| "Nothing" trademark / look-alike branding | Takedown | Name it independent ("Glyph Themer"), disclaimer "not affiliated with Nothing", no Nothing logos/fonts |
| Beat/role heuristics weak on odd music | Dull lights | Fallback to a simple band-energy → zone mapping, which always looks OK |

## 10. Milestones

| # | Deliverable | Gate |
|---|---|---|
| M0 | **Format spike**: decode real Composer `.ogg`, rebuild one by hand, plays on a Phone (2) | Phone plays our file |
| M1 | Drop audio → band-energy → frames → `.ogg` for Phone (2) | Real call shows lights in time |
| M2 | Beat/onset engine, role mapping, 4 themes, preview with phone animation | Looks good on 5 varied songs |
| M3 | Phone (1) and (2a) support via `devices.json`, install guide, landing page | Validated on hardware |
| M4 | Auto-mix chain and intensity slider | A/B listening test |
| M5 | Public launch. Then, based on demand: light editor, API + keys, (3a)/(3)/(4a) support, LLM prompt-to-theme | n/a |

## 11. Open questions for you

1. **Do you have Nothing phones to test on?** Which models? The M0 gate needs at least a Phone (2), (1), or (2a).
2. **Public site or personal tool?** This affects branding and the legal bar.
3. **Is Auto-mix v1 or can it follow M3?** The lights alone are the minimum product. I'd ship that first.
4. **Do you want the hosted API/key in v1?** I recommend not.

## Sources

- [Nothing phone series 2026 overview](https://theupgraderadar.com/nothing-phone), [Glyph Interface & Matrix wiki](https://nothing.wiki/software/glyph_interface)
- [Glyph Developer Kit](https://github.com/Nothing-Developer-Programme/Glyph-Developer-Kit), [GlyphMatrix Developer Kit](https://github.com/Nothing-Developer-Programme/GlyphMatrix-Developer-Kit)
- [Glyph Composer (Play Store)](https://play.google.com/store/apps/details?id=com.nothing.glyph.composer)
- [better-nothing-glyph-composer](https://github.com/Krishnagopal-Sinha/better-nothing-glyph-composer)
- [GlyphBeat Studio release notes (tag format)](https://github.com/AntifrizRr/GlyphBeatStudio/releases/tag/v3.0-alpha.6.0.1)

---

## 12. v0.2 decisions (local-first, public later)

### 12.1 Scope
- **Runs fully locally.** `git clone && make dev` (or `docker compose up`) gives anyone the whole app. No cloud account, no keys.
- **First target device: Phone (3a) Pro** (`24111`). The format for this phone is unverified, so M0 is now:
  1. You export a Composer ringtone from your 3a Pro (copy from `Ringtones/Compositions/`).
  2. We dump its Vorbis tags, find the zone count (26 vs 36) and the CSV column layout, and write the round-trip test.
  3. Then generate from your favourite tune and play it on the phone.
- Phone (3a) Pro's **three strips are very different from the Phone (2)'s 33 zones**, so role→zone maps need redesigning for it. Expect fewer, bolder patterns.

### 12.2 Analysis: ML + DSP, not prompts
Prompts alone can't hear audio. The pipeline is a stack of real audio analysers, behind one interface so each can be swapped.

| Need | Local option (default) | Status |
|---|---|---|
| Stems (drums/bass/vocals/other) | **HTDemucs** (MIT, 4 or 6 stem) | State of the art open source per 2026 guides |
| Beats, downbeats, BPM, song structure | **allin1** (Demucs + structure head), fallback Essentia / madmom | Found in benchmark; verify install on your Mac |
| Drum hits (kick/snare/hat) | Onsets on the separated drum stem, by frequency band | Simple, reliable, debuggable |
| Bass line/energy | Bass stem + sub-bass (20–60 Hz) envelope | Same |
| Melody/key | Chroma + pitch on the "other" stem | Optional |
| Free-text "vibe" | Optional audio-LLM or text LLM | **Unverified.** Music Flamingo (ICLR 2026) exists, but I didn't confirm weights/licence |

**Hosted APIs:** I did **not** find a verified, best-in-class hosted "music understanding" API for stems/bass/beats, so I won't invent one. Plan: define `Analyzer` as an interface (`local` now). If hosted is wanted later, benchmark candidates against the local one on the same 10 songs before adopting any. Prompts/LLM only steer *style*. They never replace analysis.

Output is one JSON, the **analysis document**: `{bpm, beats[], downbeats[], sections[], stems:{drums:{onsets[{t,band,strength}]}, bass:{env[]}, ...}}`. The mapper consumes only this, so analyser and mapper evolve independently.

### 12.3 Stack (corrected)
You said "white", "thrust", "Jess". I read these as **Vite, Rust and JS**. Tell me if that's wrong.

- **Frontend:** Vite + React + TypeScript. Waveform and timeline editor on Canvas with Web Audio.
- **Backend: Go** (single binary): upload, job queue, project storage (SQLite locally, Postgres on deploy), ffmpeg export, serving the built frontend.
- **Analysis worker: Python** sidecar (Demucs, allin1, Essentia). The ML ecosystem for this lives in Python. Go and Rust can run ONNX, but the music-specific models and tooling are Python-first, so fighting that costs weeks. The Go API talks to it over local HTTP or a job file.
- **Why Go over Rust here:** the backend is mostly I/O and orchestration, so Go ships faster. Rust earns its place only for a heavy DSP core. Revisit if profiling shows the mapper is the bottleneck. (Mapper could also compile to WASM and run in the browser for instant live re-preview.)
- **"New cloud language":** I couldn't identify what you mean. I searched and found no language named that. Newer options that did show up: Zig, Mojo (AI-focused), Gleam, Roc. None fits better than Go for this. **Recommendation: stay on Go.** If you meant a specific language, name it and I'll evaluate it.

### 12.4 System design (public-ready from day one)

```
 Browser (Vite/React)
   │  REST + SSE (job progress)
 Go API ──── SQLite/Postgres  (projects, jobs, devices)
   │   ├── Object store  (local disk → S3 later): originals, stems, exports
   │   ├── ffmpeg        (decode, trim, encode ogg, write tags)
   │   └── Job queue     (in-process now → Redis/NATS later)
   └── Analyzer worker (Python): Demucs / allin1 / Essentia → analysis.json
```

**Core entities**
```
Project   {id, name, deviceId, sourceAssetId, createdAt, updatedAt}
Asset     {id, projectId, kind(original|stem|mix|export), path, sha256, durationMs}
Analysis  {id, assetId, version, json}               // immutable, cacheable by sha256+version
Timeline  {id, projectId, version, audioEdits[], glyphBlocks[]}   // user-editable
GlyphBlock{id, zones[], startMs, endMs, curve, level, source(auto|user)}
AudioEdit {id, op(trim|cut|fade|gain|loop), startMs, endMs, params}
Job       {id, projectId, kind(analyze|generate|export), status, progress, error}
Device    {id, name, zones, fps, roleMap, tagTemplate, status}   // devices.json
```
Principles: analysis is **immutable and cached by content hash**. Edits are a **non-destructive op list** over the original (so undo/redo is free). Glyph frames are always **derived** from `glyphBlocks`, so editing a block just regenerates frames. Export is a pure function of (audio edits + blocks + device).

**Public-deploy concerns (design in, build later):** upload limits (≤20 MB, ≤5 min), per-IP rate limits, job timeouts and a GPU/CPU worker pool, auto-expiry of uploaded audio (e.g. 24 h), no auth in v1 (projects are local or anonymous links), CSP + strict MIME sniffing on uploads, containerised workers (untrusted audio goes through ffmpeg/ML), structured logs and metrics. Copyright: ToS line, short-lived storage, nothing public.

### 12.5 Editing (first-class, after AI generation)
**Audio:** trim, cut/delete a range (ripple), split, fade in/out, gain, loop-region, re-pick the best ringtone window, undo/redo, normalise. Waveform with beat-grid snapping.

**Glyph lights:** the auto-generated blocks appear on a multi-track timeline (one row per zone or zone-group). User can drag, resize, delete, add, change level/curve, mute a zone, re-run "regenerate section with theme X", lock blocks from regeneration, and switch themes without losing manual edits. Live phone preview (SVG of 3a Pro strips) in sync with playback.

Edits to audio shift the glyph blocks with them (blocks are anchored to the timeline).

### 12.6 Revised milestones

| # | Deliverable | Gate |
|---|---|---|
| M0 | **3a Pro format spike** (you send a Composer `.ogg`) → decode, rebuild, plays on your phone | Your phone shows lights |
| M1 | Go API + Vite shell, upload your favourite tune, band-energy mapper, export `.ogg` | Plays as ringtone |
| M2 | Python analyzer (stems, beats), drum/bass role mapping, themes | Looks good on 5 songs |
| M3 | Timeline editor: audio trim/cut/fade + glyph block editing + live preview | Edit → export round trip works |
| M4 | Auto-mix chain, more phones via `devices.json` | A/B listening test |
| M5 | Dockerise, limits, deploy, public launch | n/a |

### 12.7 Needed from you
1. **Your favourite tune:** drop the file into this folder (e.g. `samples/`) or give me the path.
2. **A Composer-exported `.ogg` from your 3a Pro:** make any quick composition and copy it from the phone. This unblocks M0.
3. Confirm "Vite / Rust / JS" is what you meant, and what the "new cloud language" is.

### Extra sources
- [HTDemucs and stem separation guide, 2026](https://dev.to/stevecase430/the-best-resources-for-audio-stem-separation-in-python-2026-i5j)
- [EDM source separation benchmark (includes allin1)](https://www.it-jim.com/blog/open-source-audio-source-separation-structure-analysis-edm/)
- [Beat Transformer](https://arxiv.org/pdf/2209.07140)
- [Phone (3a) Pro specs, GSMArena](https://m.gsmarena.com/nothing_phone_(3a)_pro-13649.php), [3a Pro teardown (36 zones claim)](https://nothing.community/d/28840-phone-3a-pro-teardown)
