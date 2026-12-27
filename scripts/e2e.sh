#!/usr/bin/env bash
# End-to-end smoke test against a running server: upload -> analyze -> regenerate -> export -> validate the .ogg.
# Usage: scripts/e2e.sh [base-url]   (needs curl, ffmpeg, ffprobe, python3)
set -euo pipefail
BASE=${1:-http://localhost:3156}
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
j() { python3 -c "import sys,json;d=json.load(sys.stdin);print($1)"; }

# 12 s test song: a kick every beat at 120 BPM plus an off-beat tone
ffmpeg -v error -f lavfi -i "aevalsrc='sin(2*PI*55*t)*exp(-12*mod(t,0.5))+0.3*sin(2*PI*880*t)*exp(-30*mod(t+0.25,0.5))':s=44100:d=12" -ac 2 "$T/song.wav"

curl -fsS "$BASE/healthz" >/dev/null
A=$(curl -fsS -F device=phone3a -F file=@"$T/song.wav" "$BASE/api/analyze")
ID=$(echo "$A" | j "d['id']"); N=$(echo "$A" | j "len(d['blocks'])")
echo "analyze ok: id=$ID blocks=$N"; [ "$N" -gt 0 ]

for i in $(seq 1 90); do
  S=$(curl -fsS "$BASE/api/analysis/$ID" | j "d['state']")
  [ "$S" != running ] && break; sleep 2
done
echo "analyzer state: $S"; [ "$S" != running ]

G=$(curl -fsS -H 'Content-Type: application/json' -d "{\"id\":\"$ID\",\"device\":\"phone3a\",\"density\":1.5}" "$BASE/api/generate")
echo "$G" | j "d['blocks'] and 1" >/dev/null
echo "$G" | python3 -c "import sys,json;print(json.dumps({'id':'$ID','device':'phone3a','title':'E2E','keep':[{'startMs':0,'endMs':10000}],'fadeOutMs':500,'leadMs':40,'blocks':json.load(sys.stdin)['blocks']}))" > "$T/req.json"
curl -fsS -H 'Content-Type: application/json' -d @"$T/req.json" -o "$T/out.ogg" "$BASE/api/export"

CODEC=$(ffprobe -v error -show_entries stream=codec_name -of csv=p=0 "$T/out.ogg")
DUR=$(ffprobe -v error -show_entries format=duration -of csv=p=0 "$T/out.ogg")
TAGS=$(ffprobe -v error -show_entries stream_tags=TITLE,ALBUM,AUTHOR,COMPOSER,CUSTOM1,CUSTOM2 -of default=nw=1 "$T/out.ogg" | cut -d= -f1 | sed 's/^TAG://' | sort | tr '\n' ' ')
echo "export: codec=$CODEC duration=$DUR tags=$TAGS"
[ "$CODEC" = opus ]
python3 -c "assert abs($DUR-10)<0.2, $DUR"
[ "$TAGS" = "ALBUM AUTHOR COMPOSER CUSTOM1 CUSTOM2 TITLE " ]

# bad input must be refused politely, not crash
CODE=$(curl -s -o /dev/null -w '%{http_code}' -F file=@/etc/hosts "$BASE/api/analyze"); echo "non-audio upload -> $CODE"; [ "$CODE" = 422 ]
CODE=$(curl -s -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' -d '{"id":"../../etc/passwd"}' "$BASE/api/export"); echo "bad id -> $CODE"; [ "$CODE" = 400 ]
curl -fsS "$BASE/healthz" >/dev/null
echo "E2E PASSED"
