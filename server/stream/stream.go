package stream

import (
	"fmt"
	"log"
	"net/http"
	"os/exec"
	"strconv"
	"strings"

	"tv/dlna"
	"tv/m3u"
)

var channels []m3u.Channel

func SetChannels(ch []m3u.Channel) {
	channels = ch
}

func Handler(w http.ResponseWriter, r *http.Request) {
	// Extract channel ID from /stream/{id}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/stream/"), "/")
	if len(parts) == 0 {
		http.Error(w, "missing channel id", http.StatusBadRequest)
		return
	}

	id, err := strconv.Atoi(parts[0])
	if err != nil {
		http.Error(w, "invalid channel id", http.StatusBadRequest)
		return
	}

	var ch *m3u.Channel
	for i := range channels {
		if channels[i].ID == id {
			ch = &channels[i]
			break
		}
	}

	if ch == nil {
		http.Error(w, "channel not found", http.StatusNotFound)
		return
	}

	log.Printf("Stream request: %s %s [%d] %s from %s", r.Method, r.URL.Path, ch.ID, ch.Name, r.RemoteAddr)

	// Set DLNA headers immediately (before spawning FFmpeg)
	w.Header().Set("Content-Type", dlna.ContentType)
	w.Header().Set("transferMode.dlna.org", dlna.TransferMode)
	w.Header().Set("contentFeatures.dlna.org", dlna.DLNAFlags)
	w.Header().Set("Connection", "close")

	// Handle HEAD requests — Samsung TV probes before playing
	if r.Method == http.MethodHead {
		log.Printf("HEAD response sent for [%d] %s", ch.ID, ch.Name)
		return
	}

	// Use request context so FFmpeg is killed when TV disconnects
	ctx := r.Context()

	cmd := exec.CommandContext(ctx, "ffmpeg",
		// Reduce probing — don't analyze all HLS variants
		"-probesize", "1000000",
		"-analyzeduration", "2000000",
		// Reconnect on network errors
		"-reconnect", "1",
		"-reconnect_streamed", "1",
		"-reconnect_delay_max", "5",
		"-i", ch.URL,
		// Select only the best single video and audio stream
		"-map", "0:v:0",
		"-map", "0:a:0",
		// Remux — source is already H.264/AAC, no transcoding needed
		"-c", "copy",
		"-f", "mpegts",
		"-mpegts_flags", "resend_headers",
		"pipe:1",
	)

	cmd.Stderr = &logWriter{prefix: fmt.Sprintf("[ffmpeg:%d] ", ch.ID)}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		log.Printf("pipe error: %v", err)
		http.Error(w, "pipe error", http.StatusInternalServerError)
		return
	}

	if err := cmd.Start(); err != nil {
		log.Printf("ffmpeg start error: %v", err)
		http.Error(w, "ffmpeg start error", http.StatusInternalServerError)
		return
	}

	// Stream to TV
	buf := make([]byte, 64*1024)
	for {
		n, readErr := stdout.Read(buf)
		if n > 0 {
			if _, writeErr := w.Write(buf[:n]); writeErr != nil {
				log.Printf("Stream write error [%d] %s: %v", ch.ID, ch.Name, writeErr)
				break
			}
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
		if readErr != nil {
			break
		}
	}

	cmd.Wait()
	log.Printf("Stream end: [%d] %s", ch.ID, ch.Name)
}

type logWriter struct {
	prefix string
}

func (lw *logWriter) Write(p []byte) (int, error) {
	lines := strings.Split(string(p), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			log.Printf("%s%s", lw.prefix, line)
		}
	}
	return len(p), nil
}
