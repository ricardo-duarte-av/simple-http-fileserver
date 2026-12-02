package main

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var errNotFound = errors.New("not found")

// Entry is one item of a directory listing.
type Entry struct {
	Name string    `json:"name"`
	Dir  bool      `json:"dir"`
	Size int64     `json:"size"`
	Mod  time.Time `json:"mod"`
}

// cleanVPath normalises a virtual path ("/share/a/b") so it can never climb above "/".
func cleanVPath(p string) string {
	return path.Clean("/" + p)
}

// resolve maps a virtual path to a real filesystem path inside its share.
// The virtual root "/" returns a nil share. Anything outside a share's root
// (via "..", symlinks, or hidden components when disabled) is errNotFound.
func (s *Server) resolve(vpath string) (*Share, string, error) {
	clean := cleanVPath(vpath)
	if clean == "/" {
		return nil, "", nil
	}
	name, rel, _ := strings.Cut(clean[1:], "/")
	sh := s.shares[name]
	if sh == nil {
		return nil, "", errNotFound
	}
	if !s.cfg.ShowHidden && hasHidden(rel) {
		return nil, "", errNotFound
	}
	real, err := filepath.EvalSymlinks(filepath.Join(sh.root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, "", errNotFound
	}
	if !within(sh.root, real) {
		return nil, "", errNotFound
	}
	return sh, real, nil
}

func hasHidden(rel string) bool {
	for _, part := range strings.Split(rel, "/") {
		if strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

func within(root, p string) bool {
	if root == string(filepath.Separator) {
		return true
	}
	return p == root || strings.HasPrefix(p, root+string(filepath.Separator))
}

// entryInfo returns the FileInfo for a directory entry, following symlinks
// only when they stay inside the share. ok=false means "skip this entry".
func (s *Server) entryInfo(sh *Share, dir string, de fs.DirEntry) (fi fs.FileInfo, real string, ok bool) {
	if !s.cfg.ShowHidden && strings.HasPrefix(de.Name(), ".") {
		return nil, "", false
	}
	full := filepath.Join(dir, de.Name())
	if de.Type()&fs.ModeSymlink != 0 {
		target, err := filepath.EvalSymlinks(full)
		if err != nil || !within(sh.root, target) {
			return nil, "", false
		}
		fi, err := os.Stat(target)
		if err != nil {
			return nil, "", false
		}
		return fi, target, true
	}
	fi, err := de.Info()
	if err != nil {
		return nil, "", false
	}
	if !fi.IsDir() && !fi.Mode().IsRegular() {
		return nil, "", false // sockets, devices, fifos
	}
	return fi, full, true
}

func (s *Server) listDir(sh *Share, dir string) ([]Entry, error) {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(des))
	for _, de := range des {
		fi, _, ok := s.entryInfo(sh, dir, de)
		if !ok {
			continue
		}
		e := Entry{Name: de.Name(), Dir: fi.IsDir(), Mod: fi.ModTime().UTC()}
		if !e.Dir {
			e.Size = fi.Size()
		}
		out = append(out, e)
	}
	sortEntries(out)
	return out, nil
}

func (s *Server) listShares() []Entry {
	out := make([]Entry, 0, len(s.cfg.Shares))
	for _, sh := range s.cfg.Shares {
		e := Entry{Name: sh.Name, Dir: true}
		if fi, err := os.Stat(sh.root); err == nil {
			e.Mod = fi.ModTime().UTC()
		}
		out = append(out, e)
	}
	return out
}

func sortEntries(es []Entry) {
	sort.Slice(es, func(i, j int) bool {
		if es[i].Dir != es[j].Dir {
			return es[i].Dir
		}
		return strings.ToLower(es[i].Name) < strings.ToLower(es[j].Name)
	})
}
