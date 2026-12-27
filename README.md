<p align="center"><img src="docs/hero.png" alt="Glyph Themer landing page: Any song, your Glyph" width="900"></p>

# Glyph Themer

Drop a song, get a Nothing Glyph ringtone. It separates the song into drums, bass and vocals, finds the beat and bar lines, and choreographs the lights across the phone's strips: one strip for a small hit, a pair for a bigger one, a 1-2-3 wave or all three at once for the big accents, fading with the song. Trim or cut the audio, tweak anything by hand, then export a `.ogg` for Nothing's Glyph Composer.

## Run it (Docker, nothing else needed)

    docker run -p 3156:3156 --memory 4g ghcr.io/ayan-m-dev/glyph-themer:latest

Open **http://localhost:3156**. Or, from a clone: `docker compose up --build` (first build downloads about 2.5 GB of PyTorch and models; later runs start in seconds). Give Docker at least 4 GB RAM. Nothing leaves your machine: analysis runs inside the container.

Without Docker: `make run` (needs go, node, ffmpeg), then optionally `make analyzer-setup` for the stem and beat models.

## Using it
1. Drop a song. The editor opens at once; the stem and beat analysis finishes in the background and the page upgrades itself.
2. Pick the phone, trim or cut the audio, adjust bass/mids/highs gain, **Density** and **Light lead**.
3. Press play to watch the phone preview, then **Export .ogg** and import it in Glyph Composer.

**Light lead** shifts the lights earlier. Audio output devices add delay (Bluetooth a lot); if the lights look late, raise it and export again.

## Status
- **Supported phones:** Phone (3a)/(3a) Pro (default, 36 zones), (2a), (2a) Plus, (2), (1). Layouts and tag values come from Nothing's Glyph Developer Kit and community docs (see SPEC.md v0.3).
- **Known limits:** very faint ghost notes (quiet 808 pitch moves) are deliberately left dark so the lights stay readable. Only tested on a handful of songs.
- **Not yet verified:** a file from this tool opened in Glyph Composer on real hardware. Exports satisfy every documented rule (Opus codec, six tags, zone counts, 60 fps rows) and are tested, but report any phone where import fails.
- **Analysis:** the built-in DSP is a fallback; the Docker image includes Demucs stems and the Beat This! beat model.
- **Abuse limits:** per-IP rate limits, 30 MB / 10 min caps, concurrent-job cap, 24 h file expiry. Behind a reverse proxy, run with `-trust-proxy` so limits use the real client IP.
- No accounts. Library / sharing is a placeholder.

## Testing

    make test            # Go, web and analyzer unit tests
    scripts/e2e.sh       # against a running server: upload, analyze, regenerate, export, validate the .ogg

CI runs the unit tests, builds the image, runs `scripts/e2e.sh` against the container, and only then publishes it.

## Lighting

Default style is the *composer* (`internal/glyph/compose.go`): it picks few events per strip, shapes them as flash / sweep / hold / gauge moves, and accents section changes. Details and research in `COMPOSER.md`. `style=flash` (per-hit) and `style=meter` (VU fill) remain available through the API.

## Analysis: stems and beat model (optional, recommended)

Without it the server uses a built-in analysis (three FFT bands, own beat tracker). That is fast but can get the tempo wrong (on the test song it said 129 BPM, the real grid is ~97). With the analyzer on:

- **Demucs (htdemucs)** splits the song into drums, bass, vocals and other. Kick and bass drive the big arc, vocals and other instruments the sustained holds and gauges, snares and hats the small strip.
- **Beat This!** finds beats and downbeats (bar lines).
- The editor opens at once on the built-in analysis, the analyzer runs in the background (about real time on CPU, 1 song at a time, max 6 min songs) and the page upgrades itself, keeping your manual edits if you made any.
- The timeline shows the beat grid (red = bar line) and sections (A, B, ... same letter = sounds alike). If the grid is half or double speed, use **½× / 2×**; **Click** plays a metronome on the detected beats so you can check it by ear.

Setup (local, once): `make analyzer-setup` (Python 3.12; about 2.5 GB of PyTorch, audio libraries and two model files). `make run` then picks it up automatically, or pass `-analyzer "analyzer/.venv/bin/python analyzer/analyze.py"` (env `GLYPH_ANALYZER` works too). If the analyzer is missing or fails, everything keeps working on the built-in analysis.

Docker: `docker build -t glyphthemer .` bakes both models in (no downloads at run time). Give the container at least 4 GB RAM. Beat This! weights come from a safetensors re-upload on Hugging Face (`safe-models/beat-this-final0`), pinned by SHA-256 and loaded as plain tensors; the authors' own checkpoint is at the project page of CPJKU/beat_this.

Python tests (no models needed): `analyzer/.venv/bin/python -m unittest analyzer/test_analyze.py`.
