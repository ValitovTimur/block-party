package web

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Site-local previews are keyed by the exact decimal seed, independent of the
// name, language or order of Bedrock's templates. Never publish the game cache.
func previewName(name string) bool {
	ext := filepath.Ext(name)
	if ext != ".jpg" && ext != ".png" {
		return false
	}
	id := strings.TrimSuffix(name, ext)
	seed, err := strconv.ParseInt(id, 10, 64)
	return err == nil && strconv.FormatInt(seed, 10) == id
}

func (s *Server) seedPreviews(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-cache")
	if p := me(r); p == nil || (!p.Owner && !p.CanAdd) {
		writeError(w, http.StatusForbidden, errNotAllowed)
		return
	}
	name := r.PathValue("image")
	dir := filepath.Join(s.opts.DataDir, "seed-previews")
	if name == "" {
		names := []string{}
		files, err := os.ReadDir(dir)
		if err != nil && !os.IsNotExist(err) {
			writeError(w, http.StatusInternalServerError, errors.New("could not list seed previews"))
			return
		}
		for _, f := range files {
			if f.Type().IsRegular() && previewName(f.Name()) {
				names = append(names, f.Name())
			}
		}
		writeJSON(w, http.StatusOK, names)
		return
	}
	if !previewName(name) {
		http.NotFound(w, r)
		return
	}
	// A site can provide small JPEGs to keep galleries light on mobile.
	// If missing, serve the unmodified original at either size.
	if r.URL.Query().Get("size") == "tile" {
		tile := filepath.Join("tiles", strings.TrimSuffix(name, filepath.Ext(name))+".jpg")
		if fi, err := os.Lstat(filepath.Join(dir, tile)); err == nil && fi.Mode().IsRegular() {
			name = tile
		}
	}
	// Reject links and special files. Only allow images inside this directory.
	fi, err := os.Lstat(filepath.Join(dir, name))
	if err != nil || !fi.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	f, err := os.OpenInRoot(dir, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	var head [16]byte
	n, err := f.ReadAt(head[:], 0)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	typ := http.DetectContentType(head[:n])
	if typ != "image/jpeg" && typ != "image/png" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", typ)
	http.ServeContent(w, r, name, fi.ModTime(), f)
}
