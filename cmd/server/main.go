package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"glyphthemer/internal/server"
)

func main() {
	addr := flag.String("addr", ":3156", "listen address")
	data := flag.String("data", "data", "upload dir (files auto-deleted after -ttl)")
	web := flag.String("web", "web/dist", "built frontend")
	proxy := flag.Bool("trust-proxy", false, "rate-limit by the last X-Forwarded-For entry (only behind a proxy you control)")
	ttl := flag.Duration("ttl", 24*time.Hour, "how long uploaded audio is kept")
	analyzer := flag.String("analyzer", os.Getenv("GLYPH_ANALYZER"), `stem/beat analyzer command, e.g. "analyzer/.venv/bin/python analyzer/analyze.py" (empty = built-in analysis only)`)
	analyzerTimeout := flag.Duration("analyzer-timeout", 10*time.Minute, "give up on the analyzer for one song after this long")
	flag.Parse()
	server.TrustProxy = *proxy
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		log.Fatal("ffmpeg not found in PATH")
	}
	if _, err := os.Stat(*web + "/index.html"); err != nil {
		log.Fatalf("frontend not built (%s). Run: make build", *web)
	}
	os.MkdirAll(*data, 0o755)
	go func() {
		for {
			server.Sweep(*data, *ttl)
			time.Sleep(10 * time.Minute)
		}
	}()
	hs := &http.Server{
		Addr: *addr, Handler: server.NewWith(*data, *web, server.Options{Analyzer: *analyzer, Timeout: *analyzerTimeout}),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 60 * time.Second,
		WriteTimeout: 150 * time.Second, IdleTimeout: 60 * time.Second,
	}
	go func() {
		log.Printf("Glyph Themer on http://localhost%s", *addr)
		if err := hs.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	hs.Shutdown(ctx)
}
