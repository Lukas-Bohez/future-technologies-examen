package main

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const babylonPath = "vendor/babylon-8.0.0.js"

var babylonGzip = sync.OnceValue(func() []byte {
	data, err := assets.ReadFile(babylonPath)
	if err != nil {
		return nil
	}
	var compressed bytes.Buffer
	writer, err := gzip.NewWriterLevel(&compressed, gzip.BestSpeed)
	if err != nil {
		return nil
	}
	_, writeErr := writer.Write(data)
	if writer.Close() != nil || writeErr != nil {
		return nil
	}
	return compressed.Bytes()
})

func acceptsBabylonGzip(value string) bool {
	for _, entry := range strings.Split(value, ",") {
		coding, options, received := strings.Cut(entry, ";")
		if !strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			continue
		}
		if !received {
			return true
		}
		key, value, valid := strings.Cut(strings.TrimSpace(options), "=")
		quality, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		return valid && strings.EqualFold(strings.TrimSpace(key), "q") && err == nil && quality > 0 && quality <= 1
	}
	return false
}

func serveBabylon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Vary", "Accept-Encoding")
	if r.Header.Get("Range") == "" && acceptsBabylonGzip(r.Header.Get("Accept-Encoding")) {
		if data := babylonGzip(); data != nil {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Header().Set("Content-Encoding", "gzip")
			http.ServeContent(w, r, babylonPath, time.Time{}, bytes.NewReader(data))
			return
		}
	}
	http.ServeFileFS(w, r, assets, babylonPath)
}
