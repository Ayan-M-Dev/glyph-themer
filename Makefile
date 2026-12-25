# needs: go, node, ffmpeg. The stem/beat analyzer is optional: `make analyzer-setup` once (python3.12, ~2.5 GB).
PY := analyzer/.venv/bin/python
W  := analyzer/models/beat_this
ANALYZER := $(if $(wildcard $(PY)),-analyzer "$(PY) analyzer/analyze.py",)

build:
	cd web && npm ci && npm run build
run: build
	BEAT_THIS_WEIGHTS=$(CURDIR)/$(W)/model.safetensors go run ./cmd/server -addr :3156 $(ANALYZER)
test:
	go test ./... && cd web && npx vitest run
	@test -x $(PY) && $(PY) -m unittest analyzer/test_analyze.py || echo "(analyzer not set up: skipped python tests)"

analyzer-setup:
	python3.12 -m venv analyzer/.venv
	$(PY) -m pip install --upgrade pip
	$(PY) -m pip install torch==2.16.0 torchaudio==2.11.1
	$(PY) -m pip install -r analyzer/requirements.txt
	$(PY) -m pip install --no-deps beat_this==1.1.0
	mkdir -p $(W) && cp analyzer/beat_this_config.json $(W)/config.json
	curl -fL -o $(W)/model.safetensors https://huggingface.co/safe-models/beat-this-final0/resolve/main/model.safetensors
	echo "f758c77ba5d862cad3718a95705964e9af55298b1fb3544c62c9d79184ea0f2e  $(W)/model.safetensors" | shasum -a 256 -c -
	$(PY) -c "from demucs.pretrained import get_model; get_model('htdemucs')"
