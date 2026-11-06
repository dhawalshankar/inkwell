package importer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type mapSource map[string][]byte

func (m mapSource) JSON(context.Context, string, any) error { return ErrNotFound }

func (m mapSource) File(_ context.Context, url string) ([]byte, string, error) {
	data, ok := m[url]
	if !ok {
		return nil, "", ErrNotFound
	}
	return data, "image/png", nil
}

func testImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.NRGBA{uint8(x), uint8(y), uint8(x ^ y), 255})
		}
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func encodeJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func savedImage(t *testing.T, dataDir string, saved SavedFile) (image.Image, string, []byte) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dataDir, filepath.FromSlash(saved.Path)))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if base := path.Base(saved.Path); !strings.HasPrefix(base, hex.EncodeToString(sum[:])[:32]+".") {
		t.Errorf("%s isn't named by its content's hash", saved.Path)
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("%s doesn't decode: %v", saved.Path, err)
	}
	return img, format, data
}

func TestFileSinkNamesByContent(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	logoPNG := encodePNG(t, testImage(4, 3))
	sink := NewFileSink(mapSource{"/team-logo/owls": logoPNG, "https://lh3.googleusercontent.com/d/x": logoPNG}, dir)

	dry, err := sink.Save(ctx, FileRow{Kind: FileLogo, OwnerSourceID: "team:1", URL: "/team-logo/owls"}, true)
	if err != nil || !dry.New || !strings.HasPrefix(dry.Path, "uploads/teams/") || !strings.HasSuffix(dry.Path, ".png") {
		t.Fatalf("dry run = %+v, %v", dry, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "uploads")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a dry run wrote: %v", err)
	}

	logo, err := sink.Save(ctx, FileRow{Kind: FileLogo, OwnerSourceID: "team:1", URL: "/team-logo/owls"}, false)
	if err != nil || logo != dry {
		t.Fatalf("logo = %+v, %v; dry run said %+v", logo, err, dry)
	}
	if img, _, _ := savedImage(t, dir, logo); img.Bounds().Dx() != 4 || img.Bounds().Dy() != 3 {
		t.Errorf("logo is %v", img.Bounds())
	}
	again, err := sink.Save(ctx, FileRow{Kind: FileLogo, OwnerSourceID: "team:2", URL: "/team-logo/owls"}, false)
	if err != nil || again.New || again.Path != logo.Path {
		t.Fatalf("same logo again = %+v, %v", again, err)
	}
	photo, err := sink.Save(ctx, FileRow{Kind: FilePhoto, OwnerSourceID: "player:hoot", URL: "https://lh3.googleusercontent.com/d/x"}, false)
	if err != nil || photo.Path != "private/players/"+path.Base(logo.Path) {
		t.Fatalf("photo = %+v, %v", photo, err)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "private", "players"))
	if len(entries) != 1 {
		t.Errorf("private/players has %d entries, want just the photo (no temp files)", len(entries))
	}
}

func TestFileSinkTouchesAReusedFile(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	sink := NewFileSink(mapSource{"/logo.png": encodePNG(t, testImage(4, 3))}, dir)
	f := FileRow{Kind: FileLogo, OwnerSourceID: "team:1", URL: "/logo.png"}
	saved, err := sink.Save(ctx, f, false)
	if err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(dir, filepath.FromSlash(saved.Path))
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(full, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := sink.Save(ctx, f, true); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(full); !info.ModTime().Equal(old) {
		t.Fatalf("a dry run touched the file")
	}
	if _, err := sink.Save(ctx, f, false); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(full); time.Since(info.ModTime()) > time.Minute {
		t.Fatalf("reused file not touched: %v", info.ModTime())
	}
}

func TestFileSinkScalesDownLargeImages(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	var gifData bytes.Buffer
	if err := gif.Encode(&gifData, testImage(300, 1500), nil); err != nil {
		t.Fatal(err)
	}
	sink := NewFileSink(mapSource{
		"/wide.jpg": encodeJPEG(t, testImage(2048, 1536)),
		"/tall.gif": gifData.Bytes(),
		"/edge.png": encodePNG(t, testImage(1024, 10)),
	}, dir)
	for _, tc := range []struct {
		url, format string
		w, h        int
	}{
		{"/wide.jpg", "jpeg", 1024, 768},
		{"/tall.gif", "png", 205, 1024},
		{"/edge.png", "png", 1024, 10},
	} {
		saved, err := sink.Save(ctx, FileRow{Kind: FilePhoto, OwnerSourceID: "player:x", URL: tc.url}, false)
		if err != nil {
			t.Fatalf("%s: %v", tc.url, err)
		}
		img, format, data := savedImage(t, dir, saved)
		if format != tc.format || img.Bounds().Dx() != tc.w || img.Bounds().Dy() != tc.h {
			t.Errorf("%s saved as %s %v, want %s %dx%d", tc.url, format, img.Bounds(), tc.format, tc.w, tc.h)
		}
		if len(data) > 5<<20 {
			t.Errorf("%s saved with %d bytes", tc.url, len(data))
		}
	}
}

func TestFileSinkIsDeterministic(t *testing.T) {
	src := mapSource{"/a.jpg": encodeJPEG(t, testImage(1500, 900))}
	first, err := NewFileSink(src, t.TempDir()).Save(context.Background(), FileRow{Kind: FilePhoto, URL: "/a.jpg"}, true)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewFileSink(src, t.TempDir()).Save(context.Background(), FileRow{Kind: FilePhoto, URL: "/a.jpg"}, true)
	if err != nil || second.Path != first.Path {
		t.Errorf("second run = %+v, %v; first %+v", second, err, first)
	}
}

func TestFileSinkRejectsWhatIsNoImage(t *testing.T) {
	valid := encodePNG(t, testImage(2, 2))
	sink := NewFileSink(mapSource{
		"/svg":     []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`),
		"/html":    []byte("<!doctype html><p>login"),
		"/corrupt": valid[:len(valid)/2],
		"/big":     append(bytes.Clone(valid), make([]byte, 25<<20)...),
	}, t.TempDir())
	for _, url := range []string{"/svg", "/html", "/corrupt", "/big", "/missing"} {
		_, err := sink.Save(context.Background(), FileRow{Kind: FilePhoto, OwnerSourceID: "player:x", URL: url}, false)
		var problem *FileProblem
		if !errors.As(err, &problem) || problem.URL != url {
			t.Errorf("%s: %v, want a FileProblem", url, err)
		}
	}
}

func TestApplySetsPathsButNeverConsent(t *testing.T) {
	db := newTestDB(t)
	plan := testPlan()
	img := encodePNG(t, testImage(2, 2))
	sink := NewFileSink(mapSource{"/team-logo/owls": img, "/player-image/7": img}, t.TempDir())
	diff, err := Apply(context.Background(), db.st, plan, sink, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Files.New) != 2 || diff.Files.Existing != 0 {
		t.Errorf("files = %+v", diff.Files)
	}
	got := db.query(t, "SELECT slug, image_path LIKE 'private/players/%.png', image_consent_at FROM players WHERE image_path IS NOT NULL")
	if got != "hoot|1|NULL" {
		t.Errorf("players with photos = %s", got)
	}
	if got := db.query(t, "SELECT logo_path LIKE 'uploads/teams/%.png' FROM teams WHERE slug = 'amber-owls'"); got != "1" {
		t.Errorf("logo path = %s", got)
	}
}

func TestFileSinkRefusesHugeDimensions(t *testing.T) {
	data := encodePNG(t, testImage(2, 2))
	binary.BigEndian.PutUint32(data[16:], 5000)
	binary.BigEndian.PutUint32(data[20:], 5000)
	binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
	_, err := NewFileSink(mapSource{"/huge": data}, t.TempDir()).Save(context.Background(), FileRow{Kind: FilePhoto, URL: "/huge"}, true)
	var problem *FileProblem
	if !errors.As(err, &problem) || !strings.Contains(problem.Reason, "5000×5000") {
		t.Errorf("err = %v, want a FileProblem about its size", err)
	}
}

type countingFiles struct {
	mapSource
	calls map[string]int
}

func (c *countingFiles) File(ctx context.Context, url string) ([]byte, string, error) {
	c.calls[url]++
	return c.mapSource.File(ctx, url)
}

func TestFileSinkKeepsNoImageDataBetweenPasses(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	src := &countingFiles{mapSource: mapSource{"/a.png": encodePNG(t, testImage(1500, 20))}, calls: map[string]int{}}
	sink := NewFileSink(src, dir).(*diskSink)
	row := FileRow{Kind: FilePhoto, OwnerSourceID: "player:a", URL: "/a.png"}

	dry, err := sink.Save(ctx, row, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sink.Save(ctx, row, true); err != nil || src.calls["/a.png"] != 1 {
		t.Fatalf("second dry pass fetched again (%d fetches, %v)", src.calls["/a.png"], err)
	}
	if typ := reflect.TypeOf(sink.fetched).Elem(); typ.Kind() != reflect.Struct || hasBytes(typ) {
		t.Errorf("the sink caches %v, which can hold image data", typ)
	}

	real, err := sink.Save(ctx, row, false)
	if err != nil || real != dry {
		t.Fatalf("real pass = %+v, %v; dry pass said %+v", real, err, dry)
	}
	savedImage(t, dir, real)

	src.mapSource["/a.png"] = encodePNG(t, testImage(30, 30))
	other := FileRow{Kind: FileLogo, OwnerSourceID: "team:1", URL: "/a.png"}
	if _, err := sink.Save(ctx, other, false); err == nil {
		t.Error("saved a file whose source changed since the dry pass")
	}
}

func hasBytes(t reflect.Type) bool {
	for i := range t.NumField() {
		switch f := t.Field(i).Type; f.Kind() {
		case reflect.Slice, reflect.Array, reflect.Interface, reflect.Pointer, reflect.Map:
			if f != reflect.TypeOf((*error)(nil)).Elem() {
				return true
			}
		}
	}
	return false
}
