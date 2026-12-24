package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg" // decode JPEG logos
	"image/png"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gitlab.com/niharokz/bezel/internal/config"
)

// iconSet holds the PNG app icons. They come from the logo when it is a PNG
// or JPEG file, otherwise from Bezel's built-in icons.
type iconSet struct {
	png      map[string][]byte
	logo     []byte // the logo file itself, if any
	logoType string
}

var iconSizes = map[string]struct {
	size int
	pad  float64 // share of the canvas left empty around the logo
	fill bool    // paint the theme colour behind (maskable / Apple icons)
}{
	"icon-192.png":         {192, 0.06, false},
	"icon-512.png":         {512, 0.06, false},
	"maskable-512.png":     {512, 0.22, true},
	"apple-touch-icon.png": {180, 0.14, true},
}

func buildIcons(cfg *config.Config, static fs.FS, bg string) (*iconSet, error) {
	set := &iconSet{png: map[string][]byte{}}
	var src image.Image
	if cfg.Logo.Image != "" {
		b, err := os.ReadFile(cfg.Logo.Image)
		if err != nil {
			return nil, fmt.Errorf("logo.image: %w", err)
		}
		set.logo = b
		set.logoType = mime.TypeByExtension(strings.ToLower(filepath.Ext(cfg.Logo.Image)))
		if set.logoType == "" {
			set.logoType = http.DetectContentType(b)
		}
		if img, _, err := image.Decode(bytes.NewReader(b)); err == nil {
			src = img
		}
	}
	for name, spec := range iconSizes {
		if src == nil {
			b, err := fs.ReadFile(static, "icons/"+name)
			if err != nil {
				return nil, fmt.Errorf("built-in icon %s missing: %w", name, err)
			}
			set.png[name] = b
			continue
		}
		b, err := renderIcon(src, spec.size, spec.pad, spec.fill, parseHex(bg))
		if err != nil {
			return nil, err
		}
		set.png[name] = b
	}
	return set, nil
}

func renderIcon(src image.Image, size int, pad float64, fill bool, bg color.NRGBA) ([]byte, error) {
	canvas := image.NewRGBA(image.Rect(0, 0, size, size))
	if fill {
		draw.Draw(canvas, canvas.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)
	}
	box := int(float64(size) * (1 - 2*pad))
	sb := src.Bounds()
	w, h := box, box
	if sb.Dx() > sb.Dy() {
		h = box * sb.Dy() / sb.Dx()
	} else {
		w = box * sb.Dx() / sb.Dy()
	}
	scaled := scale(src, max(w, 1), max(h, 1))
	off := image.Pt((size-w)/2, (size-h)/2)
	draw.Draw(canvas, scaled.Bounds().Add(off), scaled, image.Point{}, draw.Over)
	var buf bytes.Buffer
	if err := png.Encode(&buf, canvas); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// scale shrinks (or grows) an image with a box filter in premultiplied
// colour, which keeps transparent edges clean.
func scale(src image.Image, w, h int) *image.RGBA {
	sb := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		y0 := sb.Min.Y + y*sb.Dy()/h
		y1 := max(sb.Min.Y+(y+1)*sb.Dy()/h, y0+1)
		for x := 0; x < w; x++ {
			x0 := sb.Min.X + x*sb.Dx()/w
			x1 := max(sb.Min.X+(x+1)*sb.Dx()/w, x0+1)
			var r, g, b, a, n uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := src.At(sx, sy).RGBA()
					r, g, b, a, n = r+uint64(cr), g+uint64(cg), b+uint64(cb), a+uint64(ca), n+1
				}
			}
			dst.SetRGBA(x, y, color.RGBA{uint8(r / n >> 8), uint8(g / n >> 8), uint8(b / n >> 8), uint8(a / n >> 8)})
		}
	}
	return dst
}

func parseHex(s string) color.NRGBA {
	s = strings.TrimPrefix(s, "#")
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil || len(s) != 6 {
		return color.NRGBA{11, 23, 22, 255}
	}
	return color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
}

func (s *Server) icon(w http.ResponseWriter, r *http.Request) {
	b, ok := s.icons.png[r.PathValue("name")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Write(b)
}

func (s *Server) logo(w http.ResponseWriter, r *http.Request) {
	if s.icons.logo == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", s.icons.logoType)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	if strings.Contains(s.icons.logoType, "svg") {
		// An SVG can carry script; serve it so browsers never run it.
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	}
	w.Write(s.icons.logo)
}

func (s *Server) favicon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=86400")
	switch {
	case s.icons.logo != nil:
		s.logo(w, r)
	case s.cfg.Logo.Emoji != "":
		w.Header().Set("Content-Type", "image/svg+xml")
		fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><text x="50" y="50" font-size="84" text-anchor="middle" dominant-baseline="central">%s</text></svg>`, xmlEscape(s.cfg.Logo.Emoji))
	default:
		b, _ := fs.ReadFile(s.static, "icons/bezel.svg")
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write(b)
	}
}

func (s *Server) manifest(w http.ResponseWriter, r *http.Request) {
	short := s.cfg.Title
	if len([]rune(short)) > 12 {
		short = string([]rune(short)[:12])
	}
	m := map[string]any{
		"id":               "/",
		"name":             s.cfg.Title,
		"short_name":       short,
		"description":      s.cfg.Server.Tagline,
		"start_url":        "/",
		"scope":            "/",
		"display":          "standalone",
		"orientation":      "any",
		"background_color": s.appColor(),
		"theme_color":      s.appColor(),
		"icons": []map[string]string{
			{"src": "/icons/icon-192.png?v=" + s.assetVer, "sizes": "192x192", "type": "image/png", "purpose": "any"},
			{"src": "/icons/icon-512.png?v=" + s.assetVer, "sizes": "512x512", "type": "image/png", "purpose": "any"},
			{"src": "/icons/maskable-512.png?v=" + s.assetVer, "sizes": "512x512", "type": "image/png", "purpose": "maskable"},
		},
	}
	w.Header().Set("Content-Type", "application/manifest+json")
	w.Header().Set("Cache-Control", "no-cache")
	json.NewEncoder(w).Encode(m)
}

func (s *Server) serviceWorker(w http.ResponseWriter, r *http.Request) {
	b, err := fs.ReadFile(s.static, "js/sw.js")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	b = bytes.ReplaceAll(b, []byte("__VERSION__"), []byte(s.assetVer))
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Service-Worker-Allowed", "/")
	w.Write(b)
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}
