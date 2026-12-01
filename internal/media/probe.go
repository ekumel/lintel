package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// probeTimeout bounds a probe of a video file.
const probeTimeout = 8 * time.Second

// Info describes a video file.
type Info struct {
	// Width and Height are the picture's size in pixels.
	Width, Height int
	// Frames is how many pictures the video has.
	Frames int
	// Duration is the video's length.
	Duration time.Duration
	// Matrix is the standard the video's colours are made with.
	Matrix ui.YUVMatrix
	// FullRange tells that the video takes all of 0 to 255 rather than
	// video's range, 16 to 235.
	FullRange bool
}

// VideoInfo reads the size and the frame count of a video with ffprobe. A
// missing ffprobe is a normal error, ErrNotFound.
func VideoInfo(ctx context.Context, path string) (Info, error) {
	info, _, err := probeVideo(ctx, path)
	return info, err
}

// probeVideo reads what ffprobe says about a video, with the frame rate it
// tells as well.
func probeVideo(ctx context.Context, path string) (Info, float64, error) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return Info{}, 0, fmt.Errorf("media: ffprobe: %w", ErrNotFound)
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffprobe",
		"-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "stream=width,height,r_frame_rate,nb_frames,duration,color_space,color_range",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1",
		path,
	)
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	out, err := cmd.Output()
	if err != nil {
		return Info{}, 0, fmt.Errorf("media: ffprobe %s: %w%s", path, err, errText(errOut.String()))
	}
	return parseProbe(string(out))
}

// parseProbeOutput reads the lines ffprobe writes, of "key=value" each.
func parseProbeOutput(data string) (Info, error) {
	info, _, err := parseProbe(data)
	return info, err
}

// parseProbe reads the lines ffprobe writes: the stream's size, its frame
// rate and how long it is, and the file's own length.
func parseProbe(data string) (Info, float64, error) {
	var (
		info      Info
		fps       float64
		durations []float64
		space     string
		rangeName string
	)
	for _, line := range strings.Split(data, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "width":
			info.Width, _ = strconv.Atoi(value)
		case "height":
			info.Height, _ = strconv.Atoi(value)
		case "r_frame_rate":
			fps = parseRate(value)
		case "nb_frames":
			info.Frames, _ = strconv.Atoi(value)
		case "color_space":
			space = value
		case "color_range":
			rangeName = value
		case "duration":
			if d, err := strconv.ParseFloat(value, 64); err == nil {
				durations = append(durations, d)
			}
		}
	}
	info.Matrix = parseMatrix(space)
	info.FullRange = rangeName == "pc"
	// The stream's own length comes first, the file's after it.
	seconds := 0.0
	if len(durations) > 0 {
		seconds = durations[0]
	}
	if seconds <= 0 && len(durations) > 1 {
		seconds = durations[1]
	}
	if seconds > 0 {
		info.Duration = time.Duration(seconds * float64(time.Second))
	}
	if info.Frames <= 0 {
		// The frame count is often missing: it is told by the length and
		// the frame rate.
		info.Frames = int(math.Round(seconds * fps))
		if info.Frames <= 0 {
			info.Frames = 1
		}
	}
	if info.Width <= 0 || info.Height <= 0 {
		return Info{}, 0, errors.New("media: no video stream")
	}
	return info, fps, nil
}

// parseMatrix reads the standard of a video's colours, as ffprobe names it.
// Most videos are made for HD, so that is what an unknown name means.
func parseMatrix(name string) ui.YUVMatrix {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "bt470bg", "bt470", "smpte170m", "fcc", "smpte240m":
		return ui.BT601
	case "bt2020nc", "bt2020c", "bt2020":
		return ui.BT2020
	}
	return ui.BT709
}

// parseRate reads a frame rate as ffprobe writes it, "30/1".
func parseRate(s string) float64 {
	num, den, ok := strings.Cut(strings.TrimSpace(s), "/")
	if !ok {
		num, den = s, "1"
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(num), 64)
	if err != nil {
		return 0
	}
	d, err := strconv.ParseFloat(strings.TrimSpace(den), 64)
	if err != nil || d == 0 {
		d = 1
	}
	return n / d
}
