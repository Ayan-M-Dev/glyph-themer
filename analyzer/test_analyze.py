"""Model-free checks of the stem -> notes logic (run: analyzer/.venv/bin/python -m unittest analyzer/test_analyze.py)."""
import os
import sys
import unittest

import numpy as np

sys.path.insert(0, os.path.dirname(__file__))
import analyze as A  # noqa: E402


def clicks(freq, bpm, secs, decay=150.0):
    out = np.zeros(int(secs * A.SR), dtype=np.float32)
    step = int(60 / bpm * A.SR)
    t = np.arange(900)
    burst = (0.9 * np.sin(2 * np.pi * freq * t / A.SR) * np.exp(-t / decay)).astype(np.float32)
    for p in range(0, len(out) - 900, step):
        out[p:p + 900] += burst
    return out


def tone(freq, secs):
    t = np.arange(int(secs * A.SR)) / A.SR
    x = 0.6 * np.sin(2 * np.pi * freq * t)
    ramp = int(0.05 * A.SR)
    x[:ramp] *= np.linspace(0, 1, ramp)
    x[-ramp:] *= np.linspace(1, 0, ramp)
    return x.astype(np.float32)


class NotesFromStems(unittest.TestCase):
    def stems(self, **kw):
        silent = np.zeros(int(8 * A.SR), dtype=np.float32)
        s = {"drums": silent, "bass": silent, "vocals": silent, "other": silent}
        s.update(kw)
        return s

    def test_clap_body_in_the_drums_stem_reaches_the_high_strip(self):
        # a low-passed clap/snare: smooth 600 Hz burst, no energy under 200 Hz or over 1.5 kHz. It used to fall between the kick and hat bands.
        out = np.zeros(int(8 * A.SR), dtype=np.float32)
        t = np.arange(3000)
        burst = (0.8 * np.sin(2 * np.pi * 600 * t / A.SR) * np.hanning(3000)).astype(np.float32)
        for p in range(0, len(out) - 3000, int(0.5 * A.SR)):
            out[p:p + 3000] += burst
        high = [n for n in A.notes_from_stems(self.stems(drums=out)) if n["band"] == "high"]
        self.assertGreaterEqual(len(high), 12, high)

    def test_kick_pattern_becomes_bass_notes_on_the_beat(self):
        notes = A.notes_from_stems(self.stems(drums=clicks(80, 120, 8)))
        bass = [n for n in notes if n["band"] == "bass"]
        self.assertTrue(14 <= len(bass) <= 17, len(bass))  # ~16 beats in 8 s at 120 BPM
        gaps = np.diff([n["startMs"] for n in bass])
        self.assertTrue(np.all(np.abs(gaps - 500) < 40), gaps)
        self.assertEqual([n for n in notes if n["band"] == "mid"], [])

    def test_held_vocal_is_one_long_mid_note(self):
        notes = A.notes_from_stems(self.stems(vocals=tone(440, 8)))
        mid = [n for n in notes if n["band"] == "mid"]
        self.assertTrue(mid and max(n["endMs"] - n["startMs"] for n in mid) > 1500, mid)

    def test_hats_become_high_notes(self):
        notes = A.notes_from_stems(self.stems(drums=clicks(6000, 150, 8, decay=40.0)))
        self.assertGreater(len([n for n in notes if n["band"] == "high"]), 10)

    def test_silence_gives_no_notes(self):
        self.assertEqual(A.notes_from_stems(self.stems()), [])

    def test_merge_close_keeps_the_stronger_and_the_longer(self):
        a = {"startMs": 100, "endMs": 200, "band": "bass", "strength": 0.5, "src": "x"}
        b = {"startMs": 130, "endMs": 900, "band": "bass", "strength": 0.9, "src": "y"}
        out = A.merge_close([a, b])
        self.assertEqual(len(out), 1)
        self.assertEqual((out[0]["strength"], out[0]["endMs"]), (0.9, 900))


if __name__ == "__main__":
    unittest.main()
