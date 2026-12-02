package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func setup(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	share := filepath.Join(dir, "share")
	secret := filepath.Join(dir, "secret")
	must(t, os.MkdirAll(filepath.Join(share, "sub", "deep"), 0o755))
	must(t, os.MkdirAll(secret, 0o755))
	write(t, filepath.Join(share, "a.txt"), "hello")
	write(t, filepath.Join(share, "b.bin"), strings.Repeat("x", 100000))
	write(t, filepath.Join(share, ".hidden"), "nope")
	write(t, filepath.Join(share, "sub", "c.txt"), "c")
	write(t, filepath.Join(share, "sub", "deep", "d.txt"), "d")
	write(t, filepath.Join(secret, "pw.txt"), "secret")
	must(t, os.Symlink(secret, filepath.Join(share, "escape")))
	must(t, os.Symlink(filepath.Join(secret, "pw.txt"), filepath.Join(share, "escape.txt")))
	must(t, os.Symlink(filepath.Join(share, "a.txt"), filepath.Join(share, "link.txt")))
	must(t, os.Symlink(share, filepath.Join(share, "sub", "loop")))

	cfg := &Config{
		Listen: ListenConfig{Port: 8080},
		Zip:    ZipConfig{Compression: "deflate", Level: 5},
		Shares: []*Share{{Name: "files", Path: share}},
	}
	must(t, cfg.validate())
	ts := httptest.NewServer(NewServer(cfg).Handler())
	t.Cleanup(ts.Close)
	return ts, dir
}

func TestList(t *testing.T) {
	ts, _ := setup(t)
	var root struct{ Entries []Entry }
	getJSON(t, ts.URL+"/api/list?path=/", &root)
	if len(root.Entries) != 1 || root.Entries[0].Name != "files" || !root.Entries[0].Dir {
		t.Fatalf("root = %+v", root.Entries)
	}
	var l struct{ Entries []Entry }
	getJSON(t, ts.URL+"/api/list?path=/files", &l)
	var names []string
	for _, e := range l.Entries {
		names = append(names, e.Name)
	}
	want := "sub,a.txt,b.bin,link.txt"
	if got := strings.Join(names, ","); got != want {
		t.Fatalf("entries = %s, want %s", got, want)
	}
}

func TestTraversalBlocked(t *testing.T) {
	ts, _ := setup(t)
	for _, p := range []string{
		"/api/list?path=" + url.QueryEscape("/files/../../secret"),
		"/api/list?path=/files/escape",
		"/dl/files/escape.txt",
		"/dl/files/escape/pw.txt",
		"/dl/files/.hidden",
		"/dl/files/%2e%2e/secret/pw.txt",
		"/dl/nosuchshare/a.txt",
		"/zip?path=/files/escape",
	} {
		resp, err := http.Get(ts.URL + p)
		must(t, err)
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK || bytes.Contains(body, []byte("secret")) {
			t.Errorf("%s: status %d body %q", p, resp.StatusCode, body)
		}
	}
	// POST with a traversal name.
	resp, err := http.PostForm(ts.URL+"/zip", url.Values{"path": {"/files"}, "name": {".."}})
	must(t, err)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("zip name ..: status %d", resp.StatusCode)
	}
}

func TestDownload(t *testing.T) {
	ts, _ := setup(t)
	resp, err := http.Get(ts.URL + "/dl/files/a.txt")
	must(t, err)
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "hello" || !strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("got %q %v", b, resp.Header)
	}
	req, _ := http.NewRequest("GET", ts.URL+"/dl/files/a.txt", nil)
	req.Header.Set("Range", "bytes=1-2")
	resp, err = http.DefaultClient.Do(req)
	must(t, err)
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(b) != "el" {
		t.Fatalf("range: %d %q", resp.StatusCode, b)
	}
}

func TestZipDir(t *testing.T) {
	ts, _ := setup(t)
	files := zipFiles(t, mustGet(t, ts.URL+"/zip?path=/files/sub"))
	want := []string{"sub/", "sub/c.txt", "sub/deep/", "sub/deep/d.txt"}
	if strings.Join(files, ",") != strings.Join(want, ",") {
		t.Fatalf("zip = %v, want %v", files, want)
	}
}

func TestZipSelection(t *testing.T) {
	ts, _ := setup(t)
	resp, err := http.PostForm(ts.URL+"/zip", url.Values{"path": {"/files"}, "name": {"a.txt", "sub", "link.txt"}})
	must(t, err)
	defer resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Disposition"), "files.zip") {
		t.Fatalf("status %d %v", resp.StatusCode, resp.Header)
	}
	body, _ := io.ReadAll(resp.Body)
	files := zipFiles(t, body)
	want := []string{"a.txt", "link.txt", "sub/", "sub/c.txt", "sub/deep/", "sub/deep/d.txt"}
	if strings.Join(files, ",") != strings.Join(want, ",") {
		t.Fatalf("zip = %v, want %v", files, want)
	}
}

func TestZipWholeShareSkipsHiddenAndEscapes(t *testing.T) {
	ts, _ := setup(t)
	files := zipFiles(t, mustGet(t, ts.URL+"/zip?path=/files"))
	for _, f := range files {
		if strings.Contains(f, "hidden") || strings.Contains(f, "escape") || strings.Contains(f, "loop") || strings.Contains(f, "pw.txt") {
			t.Errorf("unexpected entry %s", f)
		}
	}
	if len(files) != 8 { // files/, a.txt, b.bin, link.txt, sub/, sub/c.txt, sub/deep/, sub/deep/d.txt
		t.Errorf("zip = %v", files)
	}
}

// --- helpers ---

func zipFiles(t *testing.T, b []byte) []string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	must(t, err)
	var out []string
	for _, f := range zr.File {
		out = append(out, f.Name)
		if !f.FileInfo().IsDir() {
			rc, err := f.Open()
			must(t, err)
			_, err = io.Copy(io.Discard, rc) // verifies CRC
			must(t, err)
			rc.Close()
		}
	}
	sort.Strings(out)
	return out
}

func mustGet(t *testing.T, u string) []byte {
	t.Helper()
	resp, err := http.Get(u)
	must(t, err)
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("GET %s: %d", u, resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	must(t, err)
	return b
}

func getJSON(t *testing.T, u string, v any) {
	t.Helper()
	must(t, json.Unmarshal(mustGet(t, u), v))
}

func write(t *testing.T, p, s string) { t.Helper(); must(t, os.WriteFile(p, []byte(s), 0o644)) }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
