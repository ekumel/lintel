// Package media classifies wallpaper files and decodes the moving ones. It
// reads GIF and APNG animations in Go, through MyGo's decoders, and leaves
// videos to ffmpeg, which is optional: a machine without it still shows the
// still pictures.
package media

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// ErrNotFound says the optional ffmpeg tools are not on the PATH. Callers
// test for it with errors.Is.
var ErrNotFound = errors.New("media: ffmpeg not found")

// Kind classifies a wallpaper file by what it takes to show it.
type Kind int

const (
	// KindUnknown is a file of a kind the shell cannot show.
	KindUnknown Kind = iota
	// KindImage is a still picture.
	KindImage
	// KindAnimated is a GIF or an APNG.
	KindAnimated
	// KindVideo is a video file.
	KindVideo
	// KindConvert is a picture only ffmpeg can turn into a PNG.
	KindConvert
)

// String returns the Chinese label of the kind: 图片 / 动图 / 视频 / 需转码 /
// 未知.
func (k Kind) String() string {
	switch k {
	case KindImage:
		return "图片"
	case KindAnimated:
		return "动图"
	case KindVideo:
		return "视频"
	case KindConvert:
		return "需转码"
	default:
		return "未知"
	}
}

// KindOf returns the kind of a file, judged by its extension, and for a PNG
// by its animation chunk too: an APNG saved as .png is an animation. An
// extension the shell does not know is KindUnknown, as an SVG is.
func KindOf(path string) Kind {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		if isAPNG(path) {
			return KindAnimated
		}
		return KindImage
	case ".jpg", ".jpeg", ".webp", ".bmp":
		return KindImage
	case ".gif", ".apng":
		return KindAnimated
	case ".mp4", ".mkv", ".webm", ".mov", ".avi", ".m4v":
		return KindVideo
	case ".tif", ".tiff", ".avif", ".heic", ".heif", ".jxl", ".ico":
		return KindConvert
	}
	return KindUnknown
}

// maxAPNGScan bounds how far into a PNG the search for the animation chunk
// goes, so that a malformed file cannot make it read forever.
const maxAPNGScan = 64

// isAPNG reports whether a file is a PNG with an animation control chunk
// before its first image data. A file that cannot be read is not one.
func isAPNG(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	var magic [8]byte
	if _, err := io.ReadFull(file, magic[:]); err != nil {
		return false
	}
	if string(magic[:]) != string(pngMagic) {
		return false
	}
	header := make([]byte, 8)
	for i := 0; i < maxAPNGScan; i++ {
		if _, err := io.ReadFull(file, header); err != nil {
			return false
		}
		size := binary.BigEndian.Uint32(header[:4])
		switch string(header[4:8]) {
		case "acTL":
			return true
		case "IDAT", "IEND":
			// The animation chunk, when there is one, comes before the
			// image data.
			return false
		}
		if _, err := file.Seek(int64(size)+4, io.SeekCurrent); err != nil {
			return false
		}
	}
	return false
}

// FitSize scales a frame to fit maxWidth, keeping the aspect ratio. The
// height stays even and never grows above the source. A source narrower
// than maxWidth keeps its size, and a maxWidth of none means no limit.
func FitSize(w, h, maxWidth int) (int, int) {
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	if maxWidth <= 0 || w <= maxWidth {
		return w, h
	}
	exact := float64(h) * float64(maxWidth) / float64(w)
	nh := int(math.Round(exact))
	if h%2 == 0 && nh%2 != 0 {
		// The height stays even, as ffmpeg's scale filter prefers, and
		// takes the nearer of the two even numbers around it.
		if exact > float64(nh) {
			nh++
		} else {
			nh--
		}
	}
	if nh < 1 {
		nh = 1
	}
	if nh > h {
		nh = h
	}
	return maxWidth, nh
}

// Available reports whether the optional ffmpeg tools are on the PATH.
func Available() bool {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return false
	}
	_, err := exec.LookPath("ffprobe")
	return err == nil
}

// Gallery lists the wallpaper files directly inside dir, sorted by name: the
// pictures, the animations and the videos the shell can show. A missing or
// unreadable directory yields no entries.
func Gallery(dir string) []string {
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	paths := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if KindOf(e.Name()) == KindUnknown {
			continue
		}
		paths = append(paths, filepath.Join(dir, e.Name()))
	}
	sort.Strings(paths)
	return paths
}

// errText returns what a command said, for an error message: a colon and
// its last words, or nothing when it said none.
func errText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	r := []rune(s)
	if len(r) > 200 {
		r = r[len(r)-200:]
	}
	return ": " + string(r)
}
