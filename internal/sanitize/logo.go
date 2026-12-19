package sanitize

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/color"
	"image/png"
	"path"

	"inkwell/internal/imagefile"
)

// fixtureLogo draws a placeholder logo from the synthetic slug: two colours
// split diagonally, stored where admin uploads go (api's logoDir).
func fixtureLogo(team identity) (rel string, data []byte, err error) {
	sum := sha256.Sum256([]byte(team.Slug))
	a := color.RGBA{sum[0], sum[1], sum[2], 255}
	b := color.RGBA{sum[3], sum[4], sum[5], 255}
	const side = 128
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			c := a
			if x+y >= side {
				c = b
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", nil, err
	}
	return path.Join("uploads/teams", imagefile.Name(buf.Bytes(), "png")), buf.Bytes(), nil
}
