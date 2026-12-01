package media

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	_ "image/gif"  // the decoders of the pictures a thumbnail shows
	_ "image/jpeg" // DecodeBitmap
	_ "image/png"  // DecodeBitmap

	"github.com/egoist/mygo/ui"
)

// ThumbnailWidth is the width a thumbnail of a wallpaper is made at.
const ThumbnailWidth = 320

// thumbnailTimeout bounds the making of one thumbnail: the ffmpeg of a
// video, or the conversion of a file MyGo cannot read.
const thumbnailTimeout = 15 * time.Second

// Thumbnail returns a small picture of path, no wider than width pixels.
//
// A video, a picture and a file that needs converting are all scaled by
// ffmpeg itself, so that a full-resolution frame is never decoded again just
// to be shrunk. Without ffmpeg, a picture Go can read still gets a thumbnail,
// decoded once and scaled down.
func Thumbnail(ctx context.Context, path string, width int) (*ui.Bitmap, error) {
	kind := KindOf(path)
	switch kind {
	case KindImage, KindAnimated, KindVideo:
		raw, err := ExtractFrameScaled(ctx, path, 1, width)
		if err == nil {
			return ui.DecodeBitmapScaled(raw, width)
		}
		if kind == KindVideo || !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		// ffmpeg is missing; a picture Go knows is still worth showing.
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil, fmt.Errorf("media: read %s: %w", path, rerr)
		}
		return ui.DecodeBitmapScaled(data, width)
	case KindConvert:
		raw, err := ConvertToPNGScaled(ctx, path, width)
		if err != nil {
			return nil, err
		}
		return ui.DecodeBitmapScaled(raw, width)
	}
	return nil, fmt.Errorf("media: %s is of an unknown kind", path)
}
