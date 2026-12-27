#!/usr/bin/env python3
"""Glyph Themer analyzer.

Usage: analyze.py <audio file> <out.json>

Splits the song into stems (Demucs: drums, bass, vocals, other), finds beats and downbeats
(Beat This!), and turns each stem into musical events ("notes") for the Go composer.
Everything here is signal processing / pretrained models; no network access at run time
(model files must already be cached, see Dockerfile / README).

Environment:
  BEAT_THIS_WEIGHTS  path to a .safetensors or .ckpt for Beat This! (default: the official
                     checkpoint via torch hub)
  GLYPH_DEVICE       cpu (default) | cuda | mps
"""
import json
import os
import subprocess
import sys
import time
import warnings

import numpy as np

warnings.filterwarnings("ignore")

SR = 44100          # Demucs native rate
FPS = 60            # same frame rate as the Go side
HOP = SR // FPS     # 735
NFFT = 2048
DEVICE = os.environ.get("GLYPH_DEVICE", "cpu")


def log(msg):
    print(f"[analyzer] {msg}", file=sys.stderr, flush=True)


def decode(path):
    """Any audio -> float32 stereo (2, n) at 44.1 kHz via ffmpeg."""
    p = subprocess.run(
        ["ffmpeg", "-v", "error", "-protocol_whitelist", "file", "-i", path, "-t", "400", "-f", "f32le", "-ac", "2", "-ar", str(SR), "-"],
        capture_output=True, check=True,
    )
    x = np.frombuffer(p.stdout, dtype=np.float32)
    return x[: len(x) // 2 * 2].reshape(-1, 2).T.copy()


def separate(wav):
    """htdemucs stems as {name: mono float32 array}."""
    import torch
    from demucs.apply import apply_model
    from demucs.pretrained import get_model

    model = get_model("htdemucs")
    model.eval()
    x = torch.from_numpy(wav)
    ref = x.mean(0)
    x = (x - ref.mean()) / (ref.std() + 1e-8)
    with torch.no_grad():
        out = apply_model(model, x[None], device=DEVICE, split=True, overlap=0.25, progress=False)[0]
    out = out * (ref.std() + 1e-8) + ref.mean()
    return {name: out[i].mean(0).numpy() for i, name in enumerate(model.sources)}


def beats_and_downbeats(wav):
    """Beat This! -> (beats, downbeats) in seconds."""
    import inspect
    import torch
    import beat_this.inference as inf

    mono = wav.mean(0)
    weights = os.environ.get("BEAT_THIS_WEIGHTS", "")
    if weights.endswith(".safetensors"):
        from safetensors.torch import load_file
        from beat_this.model.beat_tracker import BeatThis

        cfg_path = os.path.join(os.path.dirname(weights), "config.json")
        cfg = json.load(open(cfg_path)) if os.path.exists(cfg_path) else {}
        ok = set(inspect.signature(BeatThis).parameters)
        model = BeatThis(**{k: v for k, v in cfg.items() if k in ok})
        # strict=False: the rotary-embedding frequency tables are rebuilt deterministically by the model
        model.load_state_dict(load_file(weights), strict=False)
        model.eval()
        inf.load_model = lambda *a, **k: model
        ckpt = "final0"
    else:
        ckpt = weights or "final0"
    import librosa
    mono22 = librosa.resample(mono, orig_sr=SR, target_sr=22050)  # Beat This! works at 22.05 kHz
    a2b = inf.Audio2Beats(checkpoint_path=ckpt, device=DEVICE, dbn=False)
    return a2b(mono22, 22050)


def spec(x):
    import librosa
    return np.abs(librosa.stft(x, n_fft=NFFT, hop_length=HOP, center=True))


def p95(x):
    return float(np.percentile(x, 95)) if len(x) else 0.0


def flux_of(S, lo_hz=0, hi_hz=SR / 2):
    """Positive log-magnitude flux per frame, summed over the bins in [lo, hi)."""
    freqs = np.arange(S.shape[0]) * SR / NFFT
    sel = (freqs >= lo_hz) & (freqs < hi_hz)
    L = np.log1p(S[sel] * 10)
    d = np.diff(L, axis=1, prepend=L[:, :1])
    return np.maximum(d, 0).sum(0), S[sel].sum(0)


def detect(flux, env, sens=0.5, min_gap=5):
    """Peak-pick onsets: local max, above an adaptive median threshold. Mirrors the Go DetectHits."""
    d = max(p95(flux), 1e-9)
    x = flux / d
    n = len(x)
    envn = env / max(p95(env), 1e-9)
    hits, last = [], -min_gap
    for f in range(n):
        if x[f] <= 0 or envn[f] < 0.05 or f - last < min_gap:
            continue
        lo, hi = max(0, f - 3), min(n, f + 4)
        if x[f] < x[lo:hi].max() or (x[lo:f] == x[f]).any():
            continue
        w = np.median(x[max(0, f - 15): min(n, f + 16)])
        if x[f] > w * (2.2 - 1.1 * sens) + (0.12 - 0.10 * sens):
            hits.append((f, float(min(1.0, 0.5 * x[f]))))  # x is relative to the stem's p95: p95 -> 0.5, 2x p95 -> 1.0 (keeps loud vs soft)
            last = f
    return hits, envn


def to_notes(hits, envn, band, weight, src):
    """Attach a ringing length to each hit: until the envelope falls under half its post-attack peak."""
    notes = []
    n = len(envn)
    for i, (f, s) in enumerate(hits):
        limit = hits[i + 1][0] if i + 1 < len(hits) else n
        seg = envn[f: min(limit, f + 15)]
        pk = f + int(seg.argmax()) if len(seg) else f
        peak = envn[pk] if pk < n else 0
        end = pk + 1
        while end < limit and end < f + 3 * FPS and envn[end] >= 0.5 * peak:
            end += 1
        notes.append({"startMs": f * 1000 // FPS, "endMs": end * 1000 // FPS, "band": band,
                      "strength": round(min(1.0, s * weight), 3), "src": src})
    return notes


def merge_close(notes, within_ms=70):
    """Same band within 70 ms is one musical event: keep the stronger, extend to the longer."""
    out = []
    for n in sorted(notes, key=lambda n: (n["band"], n["startMs"])):
        if out and out[-1]["band"] == n["band"] and n["startMs"] - out[-1]["startMs"] < within_ms:
            keep = out[-1] if out[-1]["strength"] >= n["strength"] else n
            keep["endMs"] = max(out[-1]["endMs"], n["endMs"])
            out[-1] = keep
        else:
            out.append(n)
    return sorted(out, key=lambda n: n["startMs"])


def notes_from_stems(stems):
    S = {k: spec(v) for k, v in stems.items()}
    plan = [  # (stem, lo_hz, hi_hz, band, weight)
        ("drums", 0, 200, "bass", 1.0),       # kick
        ("bass", 0, SR / 2, "bass", 0.9),     # bass line
        ("vocals", 150, 8000, "mid", 1.0),    # singing / rap: phrases
        ("other", 150, 8000, "mid", 0.8),     # guitars, keys, synths
        ("drums", 1500, 12000, "high", 1.0),  # snare crack, hats
        ("drums", 250, 1500, "high", 0.9),    # clap / snare body: a low-passed clap has no hat band at all
    ]
    notes = []
    for stem, lo, hi, band, w in plan:
        flux, env = flux_of(S[stem], lo, hi)
        env = np.convolve(env, np.ones(3) / 3, mode="same")
        hits, envn = detect(flux, env, min_gap=4 if band == "high" else 5)
        log(f"{stem}[{lo}-{int(hi)}Hz] -> {band}: {len(hits)} onsets")
        notes += to_notes(hits, envn, band, w, stem)
    return merge_close(notes)


def main():
    src, out = sys.argv[1], sys.argv[2]
    t0 = time.time()
    wav = decode(src)
    dur = wav.shape[1] / SR
    log(f"decoded {dur:.1f}s")
    stems = separate(wav)
    log(f"stems done in {time.time() - t0:.0f}s")
    t1 = time.time()
    beats, downs = beats_and_downbeats(wav)
    log(f"beats done in {time.time() - t1:.0f}s")
    notes = notes_from_stems(stems)
    ib = np.diff(beats)
    bpm = float(60 / np.median(ib)) if len(ib) else 0.0
    res = {
        "version": 1, "analyzer": "demucs+beat_this", "durationMs": int(dur * 1000), "bpm": round(bpm, 2),
        "beats": [int(b * 1000) for b in beats], "downbeats": [int(b * 1000) for b in downs], "notes": notes,
    }
    tmp = out + ".tmp"
    with open(tmp, "w") as f:
        json.dump(res, f)
    os.replace(tmp, out)
    log(f"wrote {len(notes)} notes, {len(beats)} beats ({bpm:.1f} BPM) in {time.time() - t0:.0f}s")


if __name__ == "__main__":
    main()
