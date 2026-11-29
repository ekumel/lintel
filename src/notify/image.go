package notify

import (
	"bytes"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"
)

const maxImageBytes = 8 << 20

// imageFromData turns the body of an image-data hint, a (iiibiiay) struct,
// into an image. It rejects malformed or oversized pictures.
func imageFromData(value any) (image.Image, error) {
	fields, ok := value.([]any)
	if !ok || len(fields) < 7 {
		return nil, errors.New("image-data is not a struct")
	}
	width, ok1 := asInt(fields[0])
	height, ok2 := asInt(fields[1])
	rowstride, ok3 := asInt(fields[2])
	bits, ok5 := asInt(fields[4])
	channels, ok6 := asInt(fields[5])
	data, ok7 := fields[6].([]byte)
	if !ok1 || !ok2 || !ok3 || !ok5 || !ok6 || !ok7 {
		return nil, errors.New("image-data has the wrong field types")
	}
	if width <= 0 || height <= 0 || width*height > 4_000_000 {
		return nil, errors.New("image-data has an unsupported size")
	}
	if bits != 8 || (channels != 3 && channels != 4) {
		return nil, errors.New("image-data is not 8-bit RGB or RGBA")
	}
	if rowstride < width*channels || len(data) > maxImageBytes {
		return nil, errors.New("image-data is truncated or too large")
	}
	if rowstride*height > len(data) {
		return nil, errors.New("image-data is truncated")
	}
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		row := data[y*rowstride:]
		dst := img.Pix[y*img.Stride:]
		for x := 0; x < width; x++ {
			src := row[x*channels:]
			off := x * 4
			dst[off] = src[0]
			dst[off+1] = src[1]
			dst[off+2] = src[2]
			if channels == 4 {
				dst[off+3] = src[3]
			} else {
				dst[off+3] = 0xff
			}
		}
	}
	return img, nil
}

// imageFromPath reads a local picture sent as an image-path hint.
func imageFromPath(path string) (image.Image, error) {
	path = strings.TrimPrefix(path, "file://")
	if !strings.HasPrefix(path, "/") {
		return nil, errors.New("image-path is not absolute")
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxImageBytes {
		return nil, errors.New("image-path is too large")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}
