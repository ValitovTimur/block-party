package web

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSeedPreviews(t *testing.T) {
	s, dir := newTestServer(t)
	defer s.mgr.StopAll()
	h := s.routes()
	const base = "/api/seed-previews"
	const name = "-6778246788154565662.png"
	for _, path := range []string{base, base + "/" + name} {
		if got := call(h, "GET", path, ""); got.Code != http.StatusUnauthorized {
			t.Errorf("public %s: %d", path, got.Code)
		}
	}
	fetch := func(suffix string) *httptest.ResponseRecorder { return call(h, "GET", base+suffix, "", ownerCookie(s)) }
	if got := fetch(""); got.Code != 200 || strings.TrimSpace(got.Body.String()) != "[]" {
		t.Fatal("missing directory must be optional")
	}
	dir = filepath.Join(dir, "seed-previews")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{name, "cache.json", "1.svg", "00.jpg", "9223372036854775808.jpg"} {
		if err := os.WriteFile(filepath.Join(dir, file), img.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, name), filepath.Join(dir, "9.png")); err != nil {
		t.Fatal(err)
	}
	if got := fetch(""); got.Code != 200 || strings.TrimSpace(got.Body.String()) != `["`+name+`"]` {
		t.Errorf("list: %s", got.Body)
	}
	got := fetch("/" + name)
	if got.Code != 200 || !bytes.Equal(got.Body.Bytes(), img.Bytes()) || got.Header().Get("Content-Type") != "image/png" || got.Header().Get("Cache-Control") != "private, no-cache" {
		t.Error("wrong private preview")
	}
	if got := fetch("/" + name + "?size=tile"); !bytes.Equal(got.Body.Bytes(), img.Bytes()) {
		t.Error("missing thumbnail did not fall back to original")
	}
	if err := os.Mkdir(filepath.Join(dir, "tiles"), 0755); err != nil {
		t.Fatal(err)
	}
	var tile bytes.Buffer
	if err := jpeg.Encode(&tile, image.NewGray(image.Rect(0, 0, 1, 1)), nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tiles", "-6778246788154565662.jpg"), tile.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	if got := fetch("/" + name + "?size=tile"); !bytes.Equal(got.Body.Bytes(), tile.Bytes()) || got.Header().Get("Content-Type") != "image/jpeg" {
		t.Error("did not serve a separate JPEG thumbnail")
	}
	if got := fetch("/" + name); !bytes.Equal(got.Body.Bytes(), img.Bytes()) {
		t.Error("large view did not serve original file")
	}
	if err := os.WriteFile(filepath.Join(dir, "123.jpg"), []byte("this is not really a JPEG"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/123.jpg", "/9.png", "/cache.json", "/1.svg", "/00.jpg", "/1234.jpg", "/9223372036854775808.jpg"} {
		if got := fetch(path); got.Code != http.StatusNotFound {
			t.Errorf("unexpected response %s: %d", path, got.Code)
		}
	}
}
