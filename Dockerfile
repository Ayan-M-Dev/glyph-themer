FROM node:22-alpine AS web
WORKDIR /w
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS api
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -o /glyphthemer ./cmd/server

# Runtime: Python for the stem + beat analyzer (Demucs, Beat This!), the static Go server on top.
# ~2.5 GB image: CPU PyTorch (~1 GB), audio libs, and two model files baked in (no downloads at run time).
FROM python:3.12-slim-bookworm
RUN apt-get update && apt-get install -y --no-install-recommends ffmpeg curl ca-certificates \
    && rm -rf /var/lib/apt/lists/*
RUN pip install --no-cache-dir torch==2.16.0 torchaudio==2.11.1 --index-url https://download.pytorch.org/whl/cpu
COPY analyzer/requirements.txt /tmp/requirements.txt
RUN pip install --no-cache-dir -r /tmp/requirements.txt && pip install --no-cache-dir --no-deps beat_this==1.1.0
ENV TORCH_HOME=/models NUMBA_CACHE_DIR=/tmp/numba BEAT_THIS_WEIGHTS=/models/beat_this/model.safetensors
# Demucs htdemucs (Meta; the file name carries its checksum, demucs verifies it)
RUN python -c "from demucs.pretrained import get_model; get_model('htdemucs')"
# Beat This! weights as safetensors (data only, no code execution), pinned by hash
ARG BEAT_THIS_SHA256=f758c77ba5d862cad3718a95705964e9af55298b1fb3544c62c9d79184ea0f2e
RUN mkdir -p /models/beat_this \
    && curl -fsSL -o /models/beat_this/model.safetensors https://huggingface.co/safe-models/beat-this-final0/resolve/main/model.safetensors \
    && echo "${BEAT_THIS_SHA256}  /models/beat_this/model.safetensors" | sha256sum -c -
COPY analyzer/beat_this_config.json /models/beat_this/config.json
RUN useradd -m app && mkdir -p /app/data && chown app /app/data && chmod -R a+rX /models
WORKDIR /app
USER app
COPY --from=api /glyphthemer .
COPY --from=web /w/dist ./web/dist
COPY analyzer/analyze.py ./analyzer/analyze.py
VOLUME /app/data
EXPOSE 3156
HEALTHCHECK --interval=30s CMD python -c "import urllib.request as u; u.urlopen('http://localhost:3156/healthz')" || exit 1
ENTRYPOINT ["./glyphthemer", "-addr", ":3156", "-data", "/app/data", "-web", "/app/web/dist", "-analyzer", "python /app/analyzer/analyze.py"]
