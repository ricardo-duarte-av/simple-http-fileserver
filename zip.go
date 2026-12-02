package main

import (
	"archive/zip"
	"compress/flate"
	"context"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type zipItem struct {
	share   *Share
	real    string // resolved filesystem path
	arcName string // name inside the archive
}

// handleZip streams a ZIP archive straight into the response: nothing is
// buffered in RAM beyond small copy buffers, and nothing is written to disk.
//
//	GET  /zip?path=/share/dir                 -> whole directory
//	POST /zip  path=/share/dir&name=a&name=b  -> selected entries of that directory
func (s *Server) handleZip(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		httpError(w, http.StatusBadRequest, "bad form")
		return
	}
	base := cleanVPath(r.Form.Get("path"))
	names := r.Form["name"]

	// Resolve and validate everything before the first byte is sent, so
	// errors can still be reported with a proper status code.
	var items []zipItem
	var zipName string
	switch {
	case len(names) > 0:
		for _, n := range names {
			if n == "" || n == "." || n == ".." || strings.ContainsAny(n, `/\`) {
				httpError(w, http.StatusBadRequest, "invalid name")
				return
			}
			sh, real, err := s.resolve(path.Join(base, n))
			if err != nil || sh == nil {
				httpError(w, http.StatusNotFound, "not found: "+n)
				return
			}
			items = append(items, zipItem{sh, real, n})
		}
		if len(names) == 1 {
			zipName = names[0] + ".zip"
		} else if base == "/" {
			zipName = "files.zip"
		} else {
			zipName = path.Base(base) + ".zip"
		}
	case base == "/":
		for _, sh := range s.cfg.Shares {
			items = append(items, zipItem{sh, sh.root, sh.Name})
		}
		zipName = "files.zip"
	default:
		sh, real, err := s.resolve(base)
		if err != nil {
			httpError(w, http.StatusNotFound, "not found")
			return
		}
		items = []zipItem{{sh, real, path.Base(base)}}
		zipName = path.Base(base) + ".zip"
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", attachment(zipName))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)

	zw := zip.NewWriter(w)
	level := s.cfg.Zip.Level
	zw.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(out, level)
	})
	method := zip.Deflate
	if s.cfg.Zip.Compression == "store" {
		method = zip.Store
	}
	zs := &zipStream{s: s, zw: zw, method: method, ctx: r.Context(), buf: make([]byte, 256<<10)}
	for _, it := range items {
		if err := zs.add(it.share, it.real, it.arcName); err != nil {
			// Headers are gone; the best we can do is cut the stream so the
			// client sees a truncated (invalid) archive rather than a bogus one.
			log.Printf("zip %s: aborted: %v", base, err)
			return
		}
	}
	if err := zw.Close(); err != nil {
		log.Printf("zip %s: %v", base, err)
	}
}

type zipStream struct {
	s      *Server
	zw     *zip.Writer
	method uint16
	ctx    context.Context
	buf    []byte
}

func (z *zipStream) add(sh *Share, real, arcName string) error {
	if err := z.ctx.Err(); err != nil {
		return err
	}
	fi, err := os.Stat(real)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		hdr := &zip.FileHeader{Name: arcName + "/", Method: zip.Store, Modified: fi.ModTime()}
		hdr.SetMode(fi.Mode())
		if _, err := z.zw.CreateHeader(hdr); err != nil {
			return err
		}
		des, err := os.ReadDir(real)
		if err != nil {
			log.Printf("zip: skipping unreadable dir %s: %v", real, err)
			return nil
		}
		for _, de := range des {
			cfi, child, ok := z.s.entryInfo(sh, real, de)
			if !ok {
				continue
			}
			// Do not follow symlinked directories: avoids cycles.
			if cfi.IsDir() && de.Type()&os.ModeSymlink != 0 {
				continue
			}
			if err := z.add(sh, child, arcName+"/"+de.Name()); err != nil {
				return err
			}
		}
		return nil
	}

	f, err := os.Open(real)
	if err != nil {
		log.Printf("zip: skipping unreadable file %s: %v", real, err)
		return nil
	}
	defer f.Close()
	hdr, err := zip.FileInfoHeader(fi)
	if err != nil {
		return err
	}
	hdr.Name = filepath.ToSlash(arcName)
	hdr.Method = z.method
	w, err := z.zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	_, err = io.CopyBuffer(w, ctxReader{z.ctx, f}, z.buf)
	return err
}

// ctxReader stops a long copy as soon as the client goes away.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
