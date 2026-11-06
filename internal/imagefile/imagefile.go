// Package imagefile normalises the images Inkwell stores (team logos, player
// photos): decoded, scaled down, encoded again and named by content hash. The
// importer and the admin's uploads both go through it, so a file looks the
// same whichever way it arrived.
package imagefile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"sync"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

var accepted = map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true, "image/gif": true}

const (
	MaxSourceBytes = 25 << 20
	maxBytes       = 5 << 20
	maxSide        = 1024
	// A small file can claim a huge image, and decoding one costs up to 8 bytes
	// per pixel (16-bit PNG) before scaling.
	maxPixels   = 4096 * 4096
	jpegQuality = 85
)

// decoding lets one image at a time be decoded, as a full-size photo takes
// tens of MB once decoded.
var decoding sync.Mutex

// Reencode decodes an image and encodes it again, scaled down to fit
// maxSide: JPEG stays JPEG, anything else becomes PNG. That also drops
// whatever metadata the original file carried. The output is deterministic, so
// the same source gives the same name every time. problem says why data
// can't be used, in English, for logs and the import report.
func Reencode(data []byte) (out []byte, ext, problem string) {
	decoding.Lock()
	defer decoding.Unlock()
	if len(data) > MaxSourceBytes {
		return nil, "", fmt.Sprintf("%d bytes, over %d", len(data), MaxSourceBytes)
	}
	if ct := http.DetectContentType(data); !accepted[ct] {
		return nil, "", "not a PNG, JPEG, WebP or GIF image (" + ct + ")"
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", "can't decode: " + err.Error()
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxPixels {
		return nil, "", fmt.Sprintf("%d×%d pixels", cfg.Width, cfg.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", "can't decode: " + err.Error()
	}
	img = fit(img, maxSide)
	var buf bytes.Buffer
	if format == "jpeg" {
		ext, err = "jpg", jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality})
	} else {
		ext, err = "png", png.Encode(&buf, img)
	}
	if err != nil {
		return nil, "", "can't encode: " + err.Error()
	}
	if buf.Len() > maxBytes {
		return nil, "", fmt.Sprintf("%d bytes after re-encoding, over %d", buf.Len(), maxBytes)
	}
	return buf.Bytes(), ext, ""
}

// Name is the file name of Reencode's output: its hash and extension.
func Name(out []byte, ext string) string {
	sum := sha256.Sum256(out)
	return hex.EncodeToString(sum[:])[:32] + "." + ext
}

// ContentType is the type served for a stored file's extension.
func ContentType(ext string) string {
	switch ext {
	case ".png":
		return "image/png"
	case ".jpg":
		return "image/jpeg"
	}
	return ""
}

func fit(img image.Image, side int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= side && h <= side {
		return img
	}
	nw, nh := side, side
	if w >= h {
		nh = max(1, (h*side+w/2)/w)
	} else {
		nw = max(1, (w*side+h/2)/h)
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}
