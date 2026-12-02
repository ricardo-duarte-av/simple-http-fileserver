package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"time"
)

//go:embed web
var webFS embed.FS

type Server struct {
	cfg    *Config
	shares map[string]*Share
	static fs.FS
}

func NewServer(cfg *Config) *Server {
	s := &Server{cfg: cfg, shares: map[string]*Share{}}
	for _, sh := range cfg.Shares {
		s.shares[sh.Name] = sh
	}
	s.static, _ = fs.Sub(webFS, "web")
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(s.static)))
	mux.HandleFunc("GET /api/config", s.handleConfig)
	mux.HandleFunc("GET /api/list", s.handleList)
	mux.HandleFunc("GET /dl/{path...}", s.handleDownload)
	mux.HandleFunc("GET /zip", s.handleZip)
	mux.HandleFunc("POST /zip", s.handleZip)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok") })
	return logRequests(securityHeaders(mux))
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFileFS(w, r, s.static, "index.html")
}

func (s *Server) handleConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]any{"title": s.cfg.Title})
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	vpath := cleanVPath(r.URL.Query().Get("path"))
	sh, real, err := s.resolve(vpath)
	if err != nil {
		httpError(w, http.StatusNotFound, "not found")
		return
	}
	var entries []Entry
	if sh == nil {
		entries = s.listShares()
	} else {
		fi, err := os.Stat(real)
		if err != nil || !fi.IsDir() {
			httpError(w, http.StatusNotFound, "not a directory")
			return
		}
		if entries, err = s.listDir(sh, real); err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, fs.ErrPermission) {
				status = http.StatusForbidden
			}
			httpError(w, status, "cannot read directory")
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, map[string]any{"path": vpath, "entries": entries})
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	vpath := cleanVPath(r.PathValue("path"))
	sh, real, err := s.resolve(vpath)
	if err != nil || sh == nil {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(real)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if fi.IsDir() {
		http.Redirect(w, r, "/zip?path="+url.QueryEscape(vpath), http.StatusFound)
		return
	}
	w.Header().Set("Content-Disposition", attachment(path.Base(vpath)))
	// Never let a shared file execute in this origin.
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	http.ServeContent(w, r, fi.Name(), fi.ModTime(), f) // handles Range / resume
}

func attachment(name string) string {
	if v := mime.FormatMediaType("attachment", map[string]string{"filename": name}); v != "" {
		return v
	}
	return "attachment"
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func httpError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

// --- request logging ---

type logWriter struct {
	http.ResponseWriter
	status int
	n      int64
}

func (l *logWriter) WriteHeader(code int) {
	if l.status == 0 {
		l.status = code
	}
	l.ResponseWriter.WriteHeader(code)
}

func (l *logWriter) Write(b []byte) (int, error) {
	if l.status == 0 {
		l.status = http.StatusOK
	}
	n, err := l.ResponseWriter.Write(b)
	l.n += int64(n)
	return n, err
}

// ReadFrom keeps the sendfile fast path used by http.ServeContent.
func (l *logWriter) ReadFrom(r io.Reader) (int64, error) {
	if l.status == 0 {
		l.status = http.StatusOK
	}
	if rf, ok := l.ResponseWriter.(io.ReaderFrom); ok {
		n, err := rf.ReadFrom(r)
		l.n += n
		return n, err
	}
	return io.Copy(struct{ io.Writer }{l}, r)
}

func (l *logWriter) Unwrap() http.ResponseWriter { return l.ResponseWriter }

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		lw := &logWriter{ResponseWriter: w}
		next.ServeHTTP(lw, r)
		if r.URL.Path == "/healthz" {
			return
		}
		log.Printf("%s %s %s %d %dB %s", r.RemoteAddr, r.Method, r.URL.RequestURI(), lw.status, lw.n, time.Since(start).Round(time.Millisecond))
	})
}
