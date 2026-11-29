package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"time"
)

// convertTimeout bounds the conversion of one frame.
const convertTimeout = 15 * time.Second

// ExtractFrame returns the PNG bytes of the n-th frame of a video, counted
// from 1. The frame is written at its own size: a picture that wants a
// smaller one asks for ExtractFrameScaled. A missing ffmpeg is a normal
// error, ErrNotFound.
func ExtractFrame(ctx context.Context, path string, frame int) ([]byte, error) {
	if frame < 1 {
		frame = 1
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, fmt.Errorf("media: ffmpeg: %w", ErrNotFound)
	}
	ctx, cancel := context.WithTimeout(ctx, convertTimeout)
	defer cancel()
	// The frames are counted from 0 by ffmpeg, and the comma of the filter
	// is escaped, as the filter's own language wants it.
	filter := fmt.Sprintf("select=eq(n\\,%d)", frame-1)
	return runFFmpeg(ctx, path, filter, fmt.Sprintf("extract frame %d of %s", frame, path))
}

// ExtractFrameScaled returns the PNG bytes of the n-th frame of a video,
// counted from 1, scaled to width pixels wide. ffmpeg does the scaling, so
// that a full-resolution frame is never written nor decoded again. A missing
// ffmpeg is a normal error, ErrNotFound.
func ExtractFrameScaled(ctx context.Context, path string, frame int, width int) ([]byte, error) {
	if frame < 1 {
		frame = 1
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, fmt.Errorf("media: ffmpeg: %w", ErrNotFound)
	}
	ctx, cancel := context.WithTimeout(ctx, thumbnailTimeout)
	defer cancel()
	// The frames are counted from 0 by ffmpeg, and the comma of the filter
	// is escaped, as the filter's own language wants it.
	filter := fmt.Sprintf("select=eq(n\\,%d),%s", frame-1, scaleFilter(width))
	return runFFmpeg(ctx, path, filter, fmt.Sprintf("extract frame %d of %s", frame, path))
}

// ConvertToPNG returns the PNG bytes of the first frame of a file that MyGo
// cannot decode (tif, avif, heic, ...). ffmpeg does the conversion. A
// missing ffmpeg is a normal error, ErrNotFound.
func ConvertToPNG(ctx context.Context, path string) ([]byte, error) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, fmt.Errorf("media: ffmpeg: %w", ErrNotFound)
	}
	ctx, cancel := context.WithTimeout(ctx, convertTimeout)
	defer cancel()
	return runFFmpeg(ctx, path, "", "convert "+path)
}

// ConvertToPNGScaled returns the PNG bytes of the first frame of a file that
// MyGo cannot decode (tif, avif, heic, ...), scaled to width pixels wide.
// ffmpeg does the conversion and the scaling, so that a full-resolution
// frame is never written nor decoded again. A missing ffmpeg is a normal
// error, ErrNotFound.
func ConvertToPNGScaled(ctx context.Context, path string, width int) ([]byte, error) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, fmt.Errorf("media: ffmpeg: %w", ErrNotFound)
	}
	ctx, cancel := context.WithTimeout(ctx, thumbnailTimeout)
	defer cancel()
	return runFFmpeg(ctx, path, scaleFilter(width), "convert "+path)
}

// ScaleCoverPNG returns the PNG bytes of a picture, scaled to cover a box of
// w by h pixels: the shape of the picture is kept, and the box is covered, so
// that the picture is prepared at the screen's own resolution. ffmpeg does
// the scaling. A missing ffmpeg is a normal error, ErrNotFound.
func ScaleCoverPNG(ctx context.Context, path string, w, h int) ([]byte, error) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, fmt.Errorf("media: ffmpeg: %w", ErrNotFound)
	}
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("media: scale %s: no size", path)
	}
	ctx, cancel := context.WithTimeout(ctx, convertTimeout)
	defer cancel()
	return runFFmpeg(ctx, path, coverFilter(w, h), "scale "+path)
}

// ScaleCoverPNGBytes returns the PNG bytes of a picture, scaled to cover a
// box of w by h pixels, the way ScaleCoverPNG scales a file.
func ScaleCoverPNGBytes(ctx context.Context, raw []byte, w, h int) ([]byte, error) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, fmt.Errorf("media: ffmpeg: %w", ErrNotFound)
	}
	if w <= 0 || h <= 0 {
		return nil, errors.New("media: scale: no size")
	}
	ctx, cancel := context.WithTimeout(ctx, convertTimeout)
	defer cancel()
	args := []string{
		"-v", "error",
		"-nostdin",
		"-i", "pipe:0",
		"-vf", coverFilter(w, h),
		"-frames:v", "1",
		"-f", "image2",
		"-c:v", "png",
		"-compression_level", "1",
		"-",
	}
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	cmd.Stdin = bytes.NewReader(raw)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("media: scale picture: %w%s", err, errText(errOut.String()))
	}
	return out.Bytes(), nil
}

// coverFilter returns the ffmpeg filter that scales a picture to cover a box
// of w by h pixels, keeping its shape.
func coverFilter(w, h int) string {
	return fmt.Sprintf("scale=w=%d:h=%d:force_original_aspect_ratio=increase", w, h)
}

// scaleFilter returns the ffmpeg filter that scales a picture to width
// pixels wide, keeping its shape. A picture narrower than that keeps its
// width: ffmpeg never enlarges one.
func scaleFilter(width int) string {
	if width <= 0 {
		return "scale=iw:ih"
	}
	// The comma of the expression sits inside quotes, so that the filter's
	// own language does not read it as the separator of two filters.
	return fmt.Sprintf("scale=w='min(%d,iw)':h=-1:flags=bilinear", width)
}

// runFFmpeg writes the first frame of path as a PNG, with the filter
// applied to it, and returns the bytes. what says what the command was
// doing, in the error message.
func runFFmpeg(ctx context.Context, path string, filter string, what string) ([]byte, error) {
	args := []string{
		"-v", "error",
		"-nostdin",
		"-i", path,
	}
	if filter != "" {
		args = append(args, "-vf", filter)
	}
	args = append(args,
		"-frames:v", "1",
		"-f", "image2",
		"-c:v", "png",
		// The PNG is decoded again at once, so its size matters less than
		// the time spent compressing it: level 1 encodes a 1440p picture in
		// about a fifth of the default level's time.
		"-compression_level", "1",
		"-",
	)
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("media: %s: %w%s", what, err, errText(errOut.String()))
	}
	return out.Bytes(), nil
}

// FirstFramePNG returns the PNG bytes of the first frame of any moving or
// convertible file. A still picture is returned as it is.
func FirstFramePNG(ctx context.Context, path string) ([]byte, error) {
	switch KindOf(path) {
	case KindImage:
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("media: read %s: %w", path, err)
		}
		return data, nil
	case KindAnimated:
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("media: read %s: %w", path, err)
		}
		src, err := Animated(data)
		if err != nil {
			return nil, err
		}
		defer src.Close()
		frame, err := src.Next()
		if err != nil {
			return nil, fmt.Errorf("media: first frame of %s: %w", path, err)
		}
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		if err := enc.Encode(&buf, frame.Img); err != nil {
			return nil, fmt.Errorf("media: encode first frame of %s: %w", path, err)
		}
		return buf.Bytes(), nil
	case KindVideo:
		return ExtractFrame(ctx, path, 1)
	case KindConvert:
		return ConvertToPNG(ctx, path)
	}
	return nil, fmt.Errorf("media: %s is of an unknown kind", path)
}
