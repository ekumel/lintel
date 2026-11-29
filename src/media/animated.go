package media

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"time"

	"github.com/egoist/mygo/ui"
)

// Frame is one picture of a moving wallpaper.
type Frame struct {
	// Img is the picture, an *image.RGBA of the caller's own. It is nil
	// when the frame comes in Y′CbCr.
	Img image.Image
	// YUV is the picture in Y′CbCr, as a decoder gives it. The GPU takes
	// its planes as they are, so showing it costs no conversion. It is nil
	// when the frame comes as a picture.
	YUV *ui.YUVImage
	// Duration is how long the frame shows.
	Duration time.Duration
	// release gives the frame's memory back to the source that made it.
	release func()
}

// Release gives the frame's memory back to the source that made it, so
// that it can be used again. A frame that is not released is kept until
// the source is closed.
func (f Frame) Release() {
	if f.release != nil {
		f.release()
		f.release = nil
	}
}

// RGBA returns the frame as a picture, converting a Y′CbCr frame if that is
// what it is. The picture is a copy, so the frame's planes stay untouched.
func (f Frame) RGBA() *image.RGBA {
	if f.YUV != nil {
		return yuvToRGBA(f.YUV)
	}
	return copyImage(f.Img)
}

// Source yields the frames of a moving wallpaper. Close stops the decoder.
type Source interface {
	// Next returns the next frame; io.EOF says the source is over.
	Next() (Frame, error)
	// Close stops the decoder.
	Close() error
}

// gifMagic starts every GIF file.
var gifMagic = []byte("GIF8")

// pngMagic starts every PNG file.
var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// An animation is a frame source.
var _ Source = (*animatedSource)(nil)

// Animated opens a GIF or an APNG file as a frame source. The frames play
// again and again, as a wallpaper does. The format is told from the bytes,
// not from the name.
func Animated(data []byte) (Source, error) {
	var (
		dec ui.VideoDecoder
		err error
	)
	switch {
	case bytes.HasPrefix(data, gifMagic):
		dec, err = ui.NewGIFDecoder(data)
	case bytes.HasPrefix(data, pngMagic):
		dec, err = ui.NewAPNGDecoder(data)
	default:
		return nil, errors.New("media: not a GIF or a PNG")
	}
	if err != nil {
		return nil, fmt.Errorf("media: decode animation: %w", err)
	}
	return &animatedSource{dec: dec}, nil
}

// animatedSource plays MyGo's animation decoders, frame by frame.
type animatedSource struct {
	dec ui.VideoDecoder
}

// Next returns the next frame. The decoder draws its frames into one
// canvas, so the frame is copied out of it: what the caller keeps stays as
// it was when the frame was made.
func (s *animatedSource) Next() (Frame, error) {
	for {
		f, err := s.dec.Next()
		if err == io.EOF {
			// A wallpaper plays again, from its first frame.
			if err := s.dec.Rewind(); err != nil {
				return Frame{}, fmt.Errorf("media: rewind animation: %w", err)
			}
			continue
		}
		if err != nil {
			return Frame{}, fmt.Errorf("media: next animation frame: %w", err)
		}
		return Frame{Img: copyImage(f.Image), Duration: f.Duration}, nil
	}
}

// Close stops the decoder.
func (s *animatedSource) Close() error {
	return nil
}

// copyImage copies an image into a new *image.RGBA of its own.
func copyImage(src image.Image) *image.RGBA {
	if src == nil {
		return nil
	}
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}
