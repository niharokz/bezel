package server

import (
	"bytes"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"gitlab.com/niharokz/bezel/internal/config"
	"gitlab.com/niharokz/bezel/web"
)

func TestBuiltInIcons(t *testing.T) {
	static, _ := fs.Sub(web.FS, "static")
	for name, spec := range iconSizes {
		b, err := fs.ReadFile(static, "icons/"+name)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if s := img.Bounds().Size(); s.X != spec.size || s.Y != spec.size {
			t.Errorf("%s is %v, want %d", name, s, spec.size)
		}
		// a phone cuts these to its own shape: no corner may be see-through
		if _, _, _, a := img.At(0, 0).RGBA(); spec.fill && a != 0xffff {
			t.Errorf("%s has a see-through corner", name)
		}
	}
}

// Browsers keep a picture for a day under its address, so a new logo needs a new one.
func TestNewLogoGetsNewAddress(t *testing.T) {
	static, _ := fs.Sub(web.FS, "static")
	dir := t.TempDir()
	conf, logo := filepath.Join(dir, "config.yml"), filepath.Join(dir, "logo.png")
	if err := os.WriteFile(conf, []byte(links+"logo: { image: logo.png }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ver := func(icon string) string {
		b, err := fs.ReadFile(static, "icons/"+icon)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(logo, b, 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := config.Load(conf)
		if err != nil {
			t.Fatal(err)
		}
		s, err := New(cfg, "test")
		if err != nil {
			t.Fatal(err)
		}
		return s.assetVer
	}
	a, b, again := ver("icon-192.png"), ver("icon-512.png"), ver("icon-192.png")
	if a == b || a != again {
		t.Fatalf("versions %s, %s, %s: want new, new, the first again", a, b, again)
	}
}
