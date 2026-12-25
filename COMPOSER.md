# Composer v2: research and design

Goal: lights that look composed by a musician, not reactive to every transient.

## 1. What real composers do (measured)

Decoded the AUTHOR tag of 4 human-made 36-zone tones from glyphtones.firu.dev (research only, nothing stored in the repo) and ran them against our output.

| Tone | Bursts/s | Median burst | Dark frames | Brightness levels | Whole strip vs partial |
|---|---|---|---|---|---|
| F1 Movie Theme (markidoki) | 0.5 | 0.35 s | 7% | ~16, smooth fade | A arc partial 91% (gauge steps), C wipes, B whole |
| Fight Club (tanc) | 1.2 | 0.30 s | 24% | 39 | whole strips |
| Yo fone (nicinej) | 0.3 | 1.20 s | 51% | 14 | mostly partial (slow sweeps) |
| 500 neck hurt (onyxmusic) | 4.6 | 0.05 s | 20% | 49 | whole strips (fast sparks) |
| **Ours today** | **~19** (3 bass + 6 mid + 10 high) | 0.07-0.25 s | ~0% | 4 | whole strips |

Findings:
1. **Density is the biggest gap.** Humans fire about 0.3-1.2 events/s, we fire about 19/s. Hits blur into a constant shimmer. Contrast comes from silence.
2. **A small vocabulary of moves**, each a shape in time:
   - `flash`: whole strip, instant on, smooth decay (about 16 levels, 0.2-0.4 s)
   - `sweep`: zones light progressively along an arc (11 of 20, then 20, then fade), 0.2-0.3 s
   - `hold`: full brightness for the length of a note (0.5-1 s), no flicker
   - `gauge`: partial strip with N zones lit, N steps down as the note decays (A arc: 8, 6, 4)
   - `accent`: every strip at once, on phrase or bar starts only
3. **Phrases repeat.** The F1 tone repeats one ~2.7 s phrase (sweep, hold, pulse, gauge-down, sweep). Reuse of motifs is what reads as "composed".
4. **Events follow musical events, not a strict grid.** Only 12-21% of their light onsets fell within 60 ms of a beat from librosa's tracker. They lock to the sounds (kick, note starts), and use the beat grid mainly for deciding which moves go where. So: snap to detected onsets, use the grid for phrase and bar structure.
5. **Each strip has a role** (bass = big arc, one flash per kick/bass note; melody or sustained notes = hold/gauge; ticks and hats = the small strip, but sparse).
6. Brightness is continuous: fades use ~16 levels (multiples of 273 of 4095), not 4.

## 2. What the analysis must provide (tested on your song)

| Need | Status in our code | Evidence |
|---|---|---|
| Reliable tempo and beat grid | autocorrelation only, half/double errors possible | librosa's tracker reports 95.7 BPM for your song, ours 129 (ratio 4:3). Neither is verified, so a beat tracker with downbeats is needed |
| Downbeats / bars | none | phase-strength test on your song picks beat 0 clearly (9.5 vs 4.9-9.2), usable as a prior |
| Note onsets plus durations (hit vs sustained) | onsets only | needed for flash vs hold |
| Drum vs tonal split | none | HPSS gives percussive share of 0.36 on your song, so kick/snare can drive flashes and tonal energy can drive holds |
| Sections (intro, verse, drop) | none | agglomerative segmentation on chroma + MFCC finds 6 sections (boundaries at 10.7, 15.6, 20.6, 25.5, 30.5 s). Good enough to drive "accent on section start" |
| Repetition | none | self-similarity matrix of the same features |

Tool options (sources below):
- **Beat This!** (CPJKU, ISMIR 2024): transformer, beats and downbeats, best published accuracy, no DBN post-processing needed. Needs PyTorch or an ONNX export.
- **madmom**: RNN + DBN beat and downbeat tracking, proven, older.
- **librosa**: onset strength, HPSS, chroma/MFCC, recurrence-based segmentation. Fine for the rest.
- Pure Go (what we have): FFT, flux, autocorrelation. Enough for onsets, band energy, a DP beat tracker (Ellis 2007), and novelty-based segmentation; weaker on downbeats.

A language model is not needed for any of this. It could later pick a "style" per song, but the musical decisions above are signal processing plus rules.

## 3. Architecture

```
audio -> [Analyzer] -> Features -> [Composer] -> Block list -> [Renderer] -> frames -> Opus + tags
          (swappable)   (data)     (rules)        (editable)     (existing)
```

`Features` (new, versioned JSON): `beats[]`, `downbeats[]`, `bpm`, `sections[{start,end,energy,label}]`,
`bass/mid/high envelopes`, `percussive onsets {t, strength, band}`, `notes {start, end, band, strength}` (sustained events), `similarity` (section repeat ids).

`Composer` is deterministic and pure: `Features + Device + Params(seed, density, style) -> []Block`. It never touches audio. That makes it unit-testable on synthetic Features and tunable independently of the analyzer.

Composer rules:
1. **Budget per section**: target events/s from section energy (quiet 0.3, normal 0.8, drop 1.5), hard cap per strip. Keep only the strongest events that fit; the rest stay dark.
2. **Role assignment by device**: biggest arc takes kicks and bass notes (flash or sweep); a second strip takes sustained notes (hold, gauge); smallest takes accents and offbeat ticks. Per-phone tables replace today's band mapping.
3. **Move choice**: hit shorter than 0.25 s gives flash; longer gives hold, or gauge if its level decays. Strong hit at bar start gives sweep. Section start or downbeat of the first bar of a phrase gives accent.
4. **Motifs**: sections with the same repeat id reuse the same move sequence with small variation, so repeats look intentional.
5. **Variation limits**: no more than 2 identical moves in a row on one strip; rest after every accent.
6. **Smooth fades**: 16 brightness levels; Block gains an `curve` (`flash`, `hold`, `fade`) instead of one block per quantised step. Render evaluates the curve (editor shows one block per move; export frame values are continuous).
7. **Safety**: cap flash rate to 3 per second per strip (photosensitivity), documented in the UI.

## 4. Phases

Correction after listening tests: the 'few meaningful events per second' budget made the lights miss most kicks and snares (only 11-23% of strong audio hits got a light), which reads as out of sync. The composer now lights every hit, scaled by its strength (soft hits dimmer, not dropped), under a per-strip flash-rate cap (bass 190 ms, mid 240 ms, high 160 ms minimum gap); density lowers the strength bar. Fades are steeper so strips go dark between hits. Now 40-47% of strong hits get a light within 50 ms, 63-84% of lights sit on a real hit, each strip is dark 40-55% of the time.

Status update: phase 4 is built (Demucs stems + Beat This! in `analyzer/`, the Go server runs it in the background; see README). On the test song the old built-in tracker said 129 BPM, the model says 96.8 and its grid explains 81-98% of the stem onsets; composed lights now land within 60 ms of a beat 80% of the time (was 10-35%). Phase 5 is partly built: beat/bar/section overlay, half/double tempo fix and a metronome click; no density slider yet.

Earlier status: phases 1 and 2 are built in Go (`features.go`, `compose.go`, curve rendering in `blocks.go` and `web/src/grid.ts`). Phase 3 was done by hand once (numbers below), not as an automated harness. Phases 4 and 5 are not started.
On the test song the composed 3a export has 1.1 bursts/s, 61% dark frames, median burst 0.37 s (human tones: 0.3-1.2/s, 7-51% dark, 0.3-1.2 s).


1. **Features and Composer skeleton** (Go). Define `Features`, a `Composer` with the five moves, curve-based `Block`, 16-level render. Tests on synthetic Features: density budget, role assignment, motif reuse, curve rendering. Replace flash-per-hit generation.
2. **Better analysis in Go**: DP beat tracker, bar/downbeat guess from phase strength, novelty-based sections, sustained-note detection (envelope plateau), simple harmonic/percussive split via median filtering of the spectrogram.
3. **Regression harness**: a small set of reference tones (decoded locally, not committed) and metrics: events/s, dark fraction, fraction of strong onsets covered, repeated-section similarity, so changes are measured, not eyeballed.
4. **Optional analyzer swap**: a Beat This! or madmom sidecar behind the same `Analyzer` interface if Go-only beats/downbeats are not good enough.
5. **UI**: Style (Composed / Reactive), Density slider, section markers on the timeline, per-move editing.

## 5. What is not verified

- Everything about how the tones look on a phone (only decoded files; no hardware).
- Beat accuracy on your song (two trackers disagree; there is no ground truth).
- That the four tones above represent what listeners rate as good; they are four popular ones.

## Sources

- Beat This! (ISMIR 2024): https://arxiv.org/abs/2407.21658 , https://github.com/CPJKU/beat_this
- madmom: https://github.com/CPJKU/madmom
- librosa: https://librosa.org
- Ellis, "Beat Tracking by Dynamic Programming" (2007)
- Glow with the Flow (beat/downbeat + structure driven lighting): https://www.themoonlight.io/review/glow-with-the-flow-ai-assisted-creation-of-ambient-lightscapes-for-music-videos
- Automatic stage lighting control (rule vs generative): https://arxiv.org/html/2506.01482v2
- Stage-lighting practice: designers start from phrase and transition analysis (AuraLuxMuse, arXiv 2610.11792)

## What the human tones do (measured on 4 tones from glyphtones.firu.dev, incl. NwJxQWgRg) vs. what we did wrong

| | human tones | our v2 (before) | now |
|---|---|---|---|
| events using 1 / 3 strips | 50-95% / 0-17% | 33% / 27% | ~79% / ~4% (density 1.5) |
| strips fire together | on the same frame (68-100%) | 28 ms ripple | same frame |
| flash | peak 100%, ~350 ms, 1-u^2 shape, same every time | dim (lvl scaled by strength), (1-u)^3 spike, median lit level 0.13 | peak 100% on groove hits, 1-u^2 |
| hits per strip | ~1/s, locked to one spot in the beat, strips alternate | 2-3/s on every 8th/16th | ~1-1.7/s on the groove slots |
| dark time | 7-50% | 30% | ~15% |

Mistakes and why: (1) "every hit lights" fixed the missed-hit complaint but the analyzer reports ~5 notes/s per band, so
the glyph just mirrored noise; (2) tiering by loudness on every hit made 3-strip hits routine, and a 28 ms stagger is
invisible, so it looked like "all three at once"; (3) cubic fade + strength-scaled levels = dim twitching; (4) a
"quiet section stays home" rule silently disabled all turn-taking (first section energy is normalised to 0);
(5) the server defaulted a missing density to 0.3, so my own comparisons ran on a thinned version.

Now: groove = the top few 16th-note slots that recur bar after bar (bass 3, mid 2, high 3 at density 1); other hits only if
very loud. Coincident hits of different bands -> the louder wins, favour rotates bass/mid/high per bar. Phrase pattern per 4
bars: home, pairs, chase, bounce. All three strips only on a phrase-opening bar line (and section changes).

## Choreography (strips are not tied to a band)

Each kept hit picks 1, 2 or 3 strips by loudness (plus a bonus on the bar/beat), relative to the song:
top ~15% light every strip, the middle ~half two, the rest one. Starts are staggered 28 ms per strip
(superseded: strips that fire together now fire on the same frame; only held notes ripple).
Runs of hits within 700 ms travel round the glyph (chase, bounce or pairs, chosen per section repeat and
2 s window, so a repeated chorus replays its pattern); quiet sections (<0.3 energy) stay on the home strip.
Muted bands never light. Any strip is capped at one flash per 150 ms.

## Sync audit (Desktop song, 3a Pro export)

Measured against sharp (4 ms) band-passed transients in the decoded export, not 46 ms spectral flux:
analyzer note times are 0 to -10 ms from the true onset; the file's light attacks were +11 ms late
(frame times were floored: avg 8 ms, max 17 ms late) and are now -2 ms median, 99% within +-35 ms.
Fixed: frames sample the span they show (a hit inside a frame lights that frame at peak), frame count follows the
audio length across cuts, and an adjustable "Light lead" (default 40 ms, 0-250) shifts lights ahead of the sound in
the preview and the export, to absorb output/LED latency that cannot be measured from here.
Browser decode of the upload is sample-identical to the analysis decode; `audio.currentTime` runs ~24 ms ahead of
what is heard on a MacBook (outputLatency), far more on Bluetooth.
Choreography fixes found by plotting audio vs lights: loudest hits anchor on their home strip, a loud collision loser keeps
its own strip (pair), held notes light, holds are full brightness.

## Whole-song critique (Desktop song, 37.6 s) and what it changed

The song: intro build (0.75-8 s), groove, a bass-only drop (20.5-25.5 s: 808s + claps, no hats, the loudest part), a hat
section (25.5-30 s), groove, fade-out. Lights treated all of it alike and the drop looked smallest. Fixes:
- **Bands decide the strip count.** Hits of different bands that land within 60 ms are one event. One band sounding -> its
  strip (rotating through the phrase); two -> their two strips on the same frame; three (and a heavy enough event) -> a
  one-two-three wave (55 ms steps) that starts on the loudest band and runs in the direction of the second loudest.
  A phrase-opening bar line, and section changes, still slam all three together.
- **Event weight** = bands' strengths x loudness (new `Features.Loud`, 0..1 per frame) x room (events/s within +-1.2 s):
  loud and spacious -> big and bright, busy rolls -> small, flickering, chasing. Brightness has three tiers (4 accent,
  3 normal, 2 ghost), so the intro build, the drop and the fade-out each look like what they are.
- **Groove is judged over the 7 bars around each bar**, not the whole song (the drop has its own rhythm).
- **Analyzer** also maps drums 250-1500 Hz (clap/snare body) to the high strip. Cached `data/<id>.ext.json` from older
  analyzer versions stay valid but do not have these notes: delete them to re-analyze.
- `Compose` sorts the notes itself (unsorted input used to drop notes silently).

## Beat-by-beat audit (every strong transient of the Desktop song vs. the light attacks)

Method: 358 strong transients found with 4 ms band-passed rises (kick/808, clap/snare, hat, mixed), each checked for a light
attack within -45..+130 ms. Result after this round: **clap/snare 91% (was 79%)**; the clap misses left are inside fast hat
rolls and one at 29.4 s. Bugs found on the way:
- the per-band minimum gap (bass 190 ms, mid 240 ms, high 160 ms) dropped a clap that follows its kick by one 16th (150 ms).
  It is now a 100 ms duplicate filter; the rate limit is per strip (>=150 ms, hard) and back-to-back hits hop to the most rested strip;
- a 1-2-3 wave's last step could land 40 ms before the next hit and get it dropped by the strip cap (same fix);
- a hit with bass, mid and high all sounding (a real drum hit) now lights even when its slot is not part of the groove;
- one stray note was its own "groove" (100% of the one bar it appears in): a groove now needs two occurrences;
- in crowded passages flashes are shorter (down to 70%) and a hit there never gets all three strips (rolls blink and chase).
Known gap: the 808 line's soft pitch moves in the drop (21.1, 21.2, 21.7, 22.3 s) score 0.2 in the analyzer (or are not found), so they stay dark.
