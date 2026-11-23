package imgresize

import (
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/testkit"
)

func decode(t *testing.T, path string) (image.Image, string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, format, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img, format
}

func writeImage(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if strings.HasSuffix(path, ".png") {
		err = png.Encode(f, img)
	} else {
		err = jpeg.Encode(f, img, &jpeg.Options{Quality: 95})
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestResizeJPEG(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "poster.jpg")
	img := image.NewRGBA(image.Rect(0, 0, 1000, 1500))
	for y := range 1500 {
		for x := range 1000 {
			img.Set(x, y, color.RGBA{uint8(x / 4), uint8(y / 6), 128, 255})
		}
	}
	writeImage(t, src, img)

	out, err := Resizer{}.Resize(src, filepath.Join(dir, "img"), "poster", []int{200, 400, 2000})
	if err != nil {
		t.Fatal(err)
	}
	want := []Output{
		{filepath.Join(dir, "img", "poster-200.jpg"), 200, 300},
		{filepath.Join(dir, "img", "poster-400.jpg"), 400, 600},
		{filepath.Join(dir, "img", "poster-2000.jpg"), 1000, 1500}, // never upscaled
	}
	for i, w := range want {
		if out[i] != w {
			t.Errorf("output %d = %+v, want %+v", i, out[i], w)
		}
		got, format := decode(t, w.Path)
		if format != "jpeg" || got.Bounds().Dx() != w.Width || got.Bounds().Dy() != w.Height {
			t.Errorf("%s: %s %v", w.Path, format, got.Bounds())
		}
	}
	// The gradient survives: a pixel in the middle keeps about its colour.
	small, _ := decode(t, want[0].Path)
	r, g, _, _ := small.At(100, 150).RGBA()
	if d := int(r>>8) - 125; d < -4 || d > 4 {
		t.Errorf("red %d, want about 125", r>>8)
	}
	if d := int(g>>8) - 125; d < -4 || d > 4 {
		t.Errorf("green %d, want about 125", g>>8)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "img"))
	if len(entries) != 3 {
		t.Errorf("files: %v", entries)
	}
}

func TestResizePNGKeepsTransparency(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "logo.png")
	img := image.NewNRGBA(image.Rect(0, 0, 400, 100))
	for y := range 100 {
		for x := 200; x < 400; x++ {
			img.Set(x, y, color.NRGBA{255, 0, 0, 255}) // right half red, left half transparent
		}
	}
	writeImage(t, src, img)
	out, err := Resizer{}.Resize(src, dir, "logo", []int{200})
	if err != nil {
		t.Fatal(err)
	}
	if out[0].Path != filepath.Join(dir, "logo-200.png") || out[0].Width != 200 || out[0].Height != 50 {
		t.Fatalf("out %+v", out)
	}
	got, format := decode(t, out[0].Path)
	if format != "png" {
		t.Fatalf("format %s", format)
	}
	if _, _, _, a := got.At(10, 25).RGBA(); a != 0 {
		t.Errorf("left is not transparent: alpha %d", a>>8)
	}
	// At the border, transparent pixels must not darken the red.
	r, g, b, a := color.NRGBAModel.Convert(got.At(190, 25)).RGBA()
	if r>>8 != 255 || g != 0 || b != 0 || a>>8 != 255 {
		t.Errorf("right edge %d %d %d %d", r>>8, g>>8, b>>8, a>>8)
	}
}

func TestScaleAverages(t *testing.T) {
	// Black and white side by side become grey.
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.Set(0, 0, color.Black)
	img.Set(1, 0, color.White)
	got := Scale(img, 1, 1)
	if r, _, _, _ := got.At(0, 0).RGBA(); r>>8 != 128 {
		t.Errorf("grey = %d", r>>8)
	}
	// 3 pixels to 2: the middle one is shared.
	img = image.NewRGBA(image.Rect(0, 0, 3, 1))
	img.Set(0, 0, color.Gray{0})
	img.Set(1, 0, color.Gray{90})
	img.Set(2, 0, color.Gray{180})
	got = Scale(img, 2, 1)
	r0, _, _, _ := got.At(0, 0).RGBA()
	r1, _, _, _ := got.At(1, 0).RGBA()
	if r0>>8 != 30 || r1>>8 != 150 {
		t.Errorf("3→2 = %d, %d; want 30, 150", r0>>8, r1>>8)
	}
}

func TestTMDBFixture(t *testing.T) {
	src := testkit.Testdata(t, "recorded", "tmdb", "files", "heat-poster.jpg")
	orig, _ := decode(t, src)
	out, err := Resizer{}.Resize(src, t.TempDir(), "poster", Widths["poster"])
	if err != nil {
		t.Fatal(err)
	}
	for i, w := range Widths["poster"] {
		wantW := min(w, orig.Bounds().Dx())
		if out[i].Width != wantW {
			t.Errorf("width %d → %d, want %d", w, out[i].Width, wantW)
		}
	}
}

func TestErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "x.jpg")
	if err := os.WriteFile(bad, []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (Resizer{}).Resize(bad, dir, "x", []int{100}); err == nil {
		t.Error("not an image accepted")
	}
	if _, err := (Resizer{}).Resize(filepath.Join(dir, "missing.jpg"), dir, "x", []int{100}); !os.IsNotExist(err) {
		t.Errorf("missing: %v", err)
	}
	src := filepath.Join(dir, "ok.png")
	writeImage(t, src, image.NewRGBA(image.Rect(0, 0, 10, 10)))
	if _, err := (Resizer{}).Resize(src, dir, "x", []int{0}); err == nil {
		t.Error("width 0 accepted")
	}
}
