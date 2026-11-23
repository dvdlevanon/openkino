package ingest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png" // decode PNG pictures to re-encode them as JPEG
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
	"github.com/dvdlevanon/openkino/internal/tool/imgresize"
)

const maxPicture = 40 << 20

// fetchPicture downloads img into dir as <name>.jpg (converting other
// formats to JPEG) and returns the file name, or "" when there is none.
// An existing file is kept.
func (e *Env) fetchPicture(ctx context.Context, f provider.ImageFetcher, img *provider.Image, dir, name string) (string, error) {
	if img == nil {
		return "", nil
	}
	file := name + ".jpg"
	if _, err := os.Stat(filepath.Join(dir, file)); err == nil {
		return file, nil
	}
	data, err := e.download(ctx, f, img)
	if err != nil {
		return "", err
	}
	if http.DetectContentType(data) != "image/jpeg" {
		im, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			e.Log.Warn("picture is not an image openkino reads; skipped", "url", img.URL, "err", err)
			return "", nil
		}
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, im, &jpeg.Options{Quality: 92}); err != nil {
			return "", err
		}
		data = buf.Bytes()
	}
	return file, writeFile(filepath.Join(dir, file), data)
}

// fetchPosters adds to t.Posters the posters a has per language that t
// lacks: the main poster's file when it is the same picture, else
// poster.<language>.jpg.
func (e *Env) fetchPosters(ctx context.Context, f provider.ImageFetcher, a provider.Artwork, dir string, t *meta.TitleInfo) error {
	for _, l := range slices.Sorted(maps.Keys(a.Posters)) {
		img := a.Posters[l]
		if _, ok := t.Posters[l]; ok || img == nil {
			continue
		}
		file := ""
		if a.Poster != nil && img.URL == a.Poster.URL && t.Poster != "" {
			file = t.Poster
		} else {
			var err error
			if file, err = e.fetchPicture(ctx, f, img, dir, strings.TrimSuffix(meta.PosterFile(l), ".jpg")); err != nil {
				return err
			}
		}
		if file == "" {
			continue
		}
		if t.Posters == nil {
			t.Posters = map[string]string{}
		}
		t.Posters[l] = file
	}
	return nil
}

// fetchLogo downloads a company logo keeping PNG (for transparency) or
// JPEG; other formats (SVG) are skipped.
func (e *Env) fetchLogo(ctx context.Context, f provider.ImageFetcher, img *provider.Image, dir string) (string, error) {
	if img == nil {
		return "", nil
	}
	data, err := e.download(ctx, f, img)
	if err != nil {
		return "", err
	}
	var file string
	switch http.DetectContentType(data) {
	case "image/png":
		file = "logo.png"
	case "image/jpeg":
		file = "logo.jpg"
	default:
		return "", nil
	}
	return file, writeFile(filepath.Join(dir, file), data)
}

func (e *Env) download(ctx context.Context, f provider.ImageFetcher, img *provider.Image) ([]byte, error) {
	rc, err := f.Fetch(ctx, *img)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxPicture+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxPicture {
		return nil, fmt.Errorf("%s: picture larger than %d MiB", img.URL, maxPicture>>20)
	}
	return data, nil
}

// writeFile writes data atomically.
func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(0o644)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// People writes the job's credited people into people/ and its companies
// into companies/, with photos and logos, skipping those already there.
func (e *Env) People(ctx context.Context, j *job.Job) (string, error) {
	var entries []personEntry
	for _, dir := range []string{j.Dir(), filepath.Join(j.Dir(), seriesDir)} {
		data, err := os.ReadFile(filepath.Join(dir, peopleFile))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		var more []personEntry
		if err := json.Unmarshal(data, &more); err != nil {
			return "", fmt.Errorf("%s: %w", peopleFile, err)
		}
		entries = append(entries, more...)
	}
	added := 0
	var set *provider.Set
	for _, pe := range entries {
		dir := filepath.Join(e.L.People(), pe.ID)
		if _, err := os.Stat(filepath.Join(dir, meta.FileName)); err == nil {
			continue
		}
		if set == nil {
			var err error
			if set, err = e.Providers(ctx, provider.CapPeople); err != nil {
				return "", err
			}
		}
		p := pe.Person
		doc := &meta.Person{ID: pe.ID, IDs: meta.IDs{TMDB: p.IDs.TMDB}, Name: p.Name, AlsoKnownAs: p.AlsoKnownAs, Bio: p.Bio}
		if ids.IsIMDbPerson(p.IDs.IMDb) {
			doc.IDs.IMDb = p.IDs.IMDb
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		photo, err := e.fetchPicture(ctx, set.People, p.Photo, dir, "photo")
		if err != nil {
			return "", err
		}
		doc.Photo = photo
		if _, err := meta.Save(filepath.Join(dir, meta.FileName), doc); err != nil {
			return "", err
		}
		e.rememberPerson(doc)
		added++
	}

	companies, err := e.jobCompanies(j)
	if err != nil {
		return "", err
	}
	addedCompanies := 0
	for _, c := range companies {
		dir := filepath.Join(e.L.Companies(), c.ID)
		if _, err := os.Stat(filepath.Join(dir, meta.FileName)); err == nil {
			continue
		}
		if set == nil {
			if set, err = e.Providers(ctx, provider.CapPeople); err != nil {
				return "", err
			}
		}
		doc := &meta.Company{ID: c.ID, Name: c.Name}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		var tmdb int64
		if _, err := fmt.Sscanf(c.ID, "tmdb-%d", &tmdb); err == nil {
			doc.IDs.TMDB = tmdb
			pc, err := set.People.Company(ctx, meta.IDs{TMDB: tmdb})
			switch {
			case errors.Is(err, provider.ErrNotFound):
			case err != nil:
				return "", err
			default:
				doc.Name = firstString(pc.Name, c.Name)
				if doc.Logo, err = e.fetchLogo(ctx, set.People, pc.Logo, dir); err != nil {
					return "", err
				}
			}
		}
		if _, err := meta.Save(filepath.Join(dir, meta.FileName), doc); err != nil {
			return "", err
		}
		addedCompanies++
	}
	return fmt.Sprintf("%d new people (of %d), %d new companies (of %d)", added, len(entries), addedCompanies, len(companies)), nil
}

func (e *Env) rememberPerson(p *meta.Person) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.people != nil && p.IDs.TMDB != 0 {
		e.people[p.IDs.TMDB] = p.ID
	}
}

// jobCompanies are the companies of the job's title (or series).
func (e *Env) jobCompanies(j *job.Job) ([]meta.CompanyRef, error) {
	var out []meta.CompanyRef
	for _, p := range []string{filepath.Join(j.Dir(), meta.FileName), filepath.Join(j.Dir(), seriesDir, meta.FileName)} {
		d, err := meta.Load(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		switch x := d.(type) {
		case *meta.Movie:
			out = append(out, x.Companies...)
		case *meta.Series:
			out = append(out, x.Companies...)
		}
	}
	return out, nil
}

func firstString(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Images makes the resized copies the UI loads: the title's (and series')
// pictures into img/, and the photos and logos of its people and companies.
// Copies newer than their original are kept.
func (e *Env) Images(_ context.Context, j *job.Job) (string, error) {
	made := 0
	resize := func(dir, file, kind string) error {
		did, err := resizePicture(dir, file, kind)
		if did {
			made++
		}
		return err
	}
	for _, p := range []string{j.Dir(), filepath.Join(j.Dir(), seriesDir)} {
		for _, pic := range []struct{ file, kind string }{{"poster.jpg", "poster"}, {"backdrop.jpg", "backdrop"}, {"still.jpg", "still"}} {
			if err := resize(p, pic.file, pic.kind); err != nil {
				return "", err
			}
		}
		posters, _ := filepath.Glob(filepath.Join(p, "poster.*.jpg")) // one per language
		for _, f := range posters {
			if err := resize(p, filepath.Base(f), "poster"); err != nil {
				return "", err
			}
		}
	}
	entries, err := e.jobPeopleIDs(j)
	if err != nil {
		return "", err
	}
	for _, id := range entries {
		if err := resize(filepath.Join(e.L.People(), id), "photo.jpg", "photo"); err != nil {
			return "", err
		}
	}
	companies, err := e.jobCompanies(j)
	if err != nil {
		return "", err
	}
	for _, c := range companies {
		dir := filepath.Join(e.L.Companies(), c.ID)
		for _, f := range []string{"logo.png", "logo.jpg"} {
			if err := resize(dir, f, "logo"); err != nil {
				return "", err
			}
		}
	}
	return fmt.Sprintf("%d picture(s) resized", made), nil
}

// resizePicture makes the resized copies of dir/file into dir/img/, unless
// they are newer than it; it reports whether it made them. A missing
// picture is not an error.
func resizePicture(dir, file, kind string) (bool, error) {
	if file == "" {
		return false, nil
	}
	src := filepath.Join(dir, file)
	fi, err := os.Stat(src)
	if err != nil {
		return false, nil //nolint:nilerr // a picture that never came is not an error
	}
	name := strings.TrimSuffix(file, filepath.Ext(file))
	widths := imgresize.Widths[kind]
	fresh := true
	for _, w := range widths {
		out := filepath.Join(dir, "img", fmt.Sprintf("%s-%d%s", name, w, outExt(file)))
		if ofi, err := os.Stat(out); err != nil || ofi.ModTime().Before(fi.ModTime()) {
			fresh = false
			break
		}
	}
	if fresh {
		return false, nil
	}
	if _, err := (imgresize.Resizer{}).Resize(src, filepath.Join(dir, "img"), name, widths); err != nil {
		return false, err
	}
	return true, nil
}

func outExt(file string) string {
	if strings.EqualFold(filepath.Ext(file), ".png") {
		return ".png"
	}
	return ".jpg"
}

func (e *Env) jobPeopleIDs(j *job.Job) ([]string, error) {
	var out []string
	for _, dir := range []string{j.Dir(), filepath.Join(j.Dir(), seriesDir)} {
		data, err := os.ReadFile(filepath.Join(dir, peopleFile))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var entries []personEntry
		if err := json.Unmarshal(data, &entries); err != nil {
			return nil, err
		}
		for _, pe := range entries {
			out = append(out, pe.ID)
		}
	}
	return out, nil
}
