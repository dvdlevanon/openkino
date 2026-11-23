// Package imgresize is the ImageResizer tool: it makes the smaller copies
// of posters, backdrops, stills, photos and logos that the UI loads. JPEG
// stays JPEG; PNG (company logos) stays PNG, keeping transparency. Images
// are only ever made smaller.
package imgresize

import (
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
)

// Widths are the copies made of each kind of image, in pixels.
var Widths = map[string][]int{
	"poster":   {200, 400, 800},
	"backdrop": {640, 1280},
	"still":    {400, 800},
	"photo":    {200, 400},
	"logo":     {200, 400},
}

// DefaultQuality is the JPEG quality of the copies.
const DefaultQuality = 85

// Output is one copy written.
type Output struct {
	Path          string
	Width, Height int
}

// Resizer makes resized copies.
type Resizer struct {
	// Quality is the JPEG quality, 1-100; 0 means DefaultQuality.
	Quality int
}

// Resize writes copies of the image at src into dir as <name>-<width>.jpg
// (or .png), one per width, keeping the aspect ratio. A copy is never wider
// than the original: asking for more gives the original size. Files are
// written atomically and replaced if present.
func (r Resizer) Resize(src, dir, name string, widths []int) ([]Output, error) {
	f, err := os.Open(src)
	if err != nil {
		return nil, err
	}
	img, format, err := image.Decode(f)
	f.Close()
	if err != nil {
		return nil, fmt.Errorf("resize %s: %w", filepath.Base(src), err)
	}
	ext := ".jpg"
	switch format {
	case "jpeg":
	case "png":
		ext = ".png"
	default:
		return nil, fmt.Errorf("resize %s: %s images are not supported (only JPEG and PNG)", filepath.Base(src), format)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	b := img.Bounds()
	var out []Output
	for _, w := range widths {
		if w <= 0 {
			return nil, fmt.Errorf("resize: width %d", w)
		}
		dw := min(w, b.Dx())
		dh := max(1, (b.Dy()*dw+b.Dx()/2)/b.Dx())
		scaled := Scale(img, dw, dh)
		path := filepath.Join(dir, name+"-"+strconv.Itoa(w)+ext)
		if err := r.write(path, scaled, ext); err != nil {
			return nil, err
		}
		out = append(out, Output{Path: path, Width: dw, Height: dh})
	}
	return out, nil
}

func (r Resizer) write(path string, img image.Image, ext string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after the rename
	q := r.Quality
	if q == 0 {
		q = DefaultQuality
	}
	if ext == ".png" {
		err = png.Encode(tmp, img)
	} else {
		err = jpeg.Encode(tmp, img, &jpeg.Options{Quality: q})
	}
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return os.Rename(tmp.Name(), path)
}

// Scale resizes img to w×h by area averaging: each output pixel is the
// mean of the source area it covers (weighted at the edges), in
// premultiplied colour so transparent pixels do not darken their
// neighbours. It is meant for shrinking.
func Scale(img image.Image, w, h int) *image.RGBA {
	src := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(src, src.Bounds(), img, img.Bounds().Min, draw.Src)
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()

	// Horizontal pass: sw×sh → w×sh, then vertical: w×sh → w×h.
	tmp := make([]float64, w*sh*4)
	for x := range w {
		for _, c := range spans(x, w, sw) {
			for y := range sh {
				p := src.Pix[y*src.Stride+c.i*4:]
				t := tmp[(y*w+x)*4:]
				for k := range 4 {
					t[k] += float64(p[k]) * c.weight
				}
			}
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		cs := spans(y, h, sh)
		for x := range w {
			var acc [4]float64
			for _, c := range cs {
				t := tmp[(c.i*w+x)*4:]
				for k := range 4 {
					acc[k] += t[k] * c.weight
				}
			}
			p := dst.Pix[y*dst.Stride+x*4:]
			for k := range 4 {
				p[k] = uint8(min(255, max(0, acc[k]+0.5)))
			}
		}
	}
	return dst
}

type contribution struct {
	i      int
	weight float64
}

// spans returns the source pixels output pixel i (of n) covers, out of
// srcN, with weights summing to 1.
func spans(i, n, srcN int) []contribution {
	scale := float64(srcN) / float64(n)
	start, end := float64(i)*scale, float64(i+1)*scale
	var out []contribution
	for s := int(start); s < srcN && float64(s) < end; s++ {
		lo, hi := max(start, float64(s)), min(end, float64(s+1))
		if hi > lo {
			out = append(out, contribution{s, (hi - lo) / scale})
		}
	}
	return out
}
