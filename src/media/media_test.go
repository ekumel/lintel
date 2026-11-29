package media

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestKindOf(t *testing.T) {
	cases := []struct {
		name string
		want Kind
	}{
		{"picture.png", KindImage},
		{"picture.jpg", KindImage},
		{"picture.jpeg", KindImage},
		{"picture.webp", KindImage},
		{"picture.bmp", KindImage},
		{"picture.PNG", KindImage},
		{"moving.gif", KindAnimated},
		{"moving.apng", KindAnimated},
		{"clip.mp4", KindVideo},
		{"clip.mkv", KindVideo},
		{"clip.webm", KindVideo},
		{"clip.mov", KindVideo},
		{"clip.avi", KindVideo},
		{"clip.m4v", KindVideo},
		{"scan.tif", KindConvert},
		{"scan.tiff", KindConvert},
		{"shot.avif", KindConvert},
		{"shot.heic", KindConvert},
		{"shot.heif", KindConvert},
		{"shot.jxl", KindConvert},
		{"shot.ico", KindConvert},
		{"drawing.svg", KindUnknown},
		{"plain", KindUnknown},
		{"/home/xumel/pictures/.hidden", KindUnknown},
	}
	for _, c := range cases {
		if got := KindOf(c.name); got != c.want {
			t.Errorf("KindOf(%q) = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestKindOfAPNGNamedPNG(t *testing.T) {
	dir := t.TempDir()
	// A PNG signature, then an animation control chunk: this is an APNG
	// saved with the .png extension.
	data := append([]byte{}, pngMagic...)
	data = append(data, 0, 0, 0, 8)          // chunk size
	data = append(data, "acTL"...)           // chunk type
	data = append(data, make([]byte, 12)...) // chunk data and CRC
	apng := filepath.Join(dir, "moving.png")
	if err := os.WriteFile(apng, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := KindOf(apng); got != KindAnimated {
		t.Errorf("KindOf(APNG named .png) = %v, want %v", got, KindAnimated)
	}

	// A plain PNG ends before any animation chunk and stays a picture.
	plain := filepath.Join(dir, "still.png")
	if err := os.WriteFile(plain, pngMagic, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := KindOf(plain); got != KindImage {
		t.Errorf("KindOf(plain .png) = %v, want %v", got, KindImage)
	}
}

func TestKindString(t *testing.T) {
	cases := []struct {
		kind Kind
		want string
	}{
		{KindImage, "图片"},
		{KindAnimated, "动图"},
		{KindVideo, "视频"},
		{KindConvert, "需转码"},
		{KindUnknown, "未知"},
	}
	for _, c := range cases {
		if got := c.kind.String(); got != c.want {
			t.Errorf("Kind(%d).String() = %q, want %q", c.kind, got, c.want)
		}
	}
}

func TestFitSize(t *testing.T) {
	cases := []struct {
		name           string
		w, h, maxWidth int
		wantW, wantH   int
	}{
		{"a wide source shrinks", 3840, 2160, 1920, 1920, 1080},
		{"a small source keeps its size", 640, 480, 1920, 640, 480},
		{"no limit keeps the size", 1920, 1080, 0, 1920, 1080},
		{"an odd height is kept", 1000, 333, 100, 100, 33},
		{"an even height stays even", 1000, 494, 100, 100, 50},
		{"a square shrinks to a square", 1000, 1000, 250, 250, 250},
	}
	for _, c := range cases {
		w, h := FitSize(c.w, c.h, c.maxWidth)
		if w != c.wantW || h != c.wantH {
			t.Errorf("FitSize(%d, %d, %d) = %d, %d, want %d, %d", c.w, c.h, c.maxWidth, w, h, c.wantW, c.wantH)
		}
	}
}

func TestFitSizeKeepsTheHeightEven(t *testing.T) {
	for _, h := range []int{100, 200, 400, 494, 500, 1000} {
		_, got := FitSize(1000, h, 100)
		if got%2 != 0 {
			t.Errorf("FitSize(1000, %d, 100) has an odd height %d", h, got)
		}
	}
}

func TestVideoSize(t *testing.T) {
	cases := []struct {
		name         string
		w, h, screen int
		wantW, wantH int
	}{
		{"a wide source shrinks to the screen", 3840, 2160, 1920, 1920, 1080},
		{"a narrow source grows to the screen", 1280, 720, 2560, 2560, 1440},
		{"a small source keeps its size", 640, 480, 2560, 640, 480},
		{"no screen keeps the size", 1920, 1080, 0, 1920, 1080},
		{"a doubled screen doubles the size", 1920, 1080, 3840, 3840, 2160},
		{"a much wider screen leaves the size alone", 640, 480, 2560, 640, 480},
	}
	for _, c := range cases {
		w, h := VideoSize(c.w, c.h, c.screen)
		if w != c.wantW || h != c.wantH {
			t.Errorf("VideoSize(%d, %d, %d) = %d, %d, want %d, %d", c.w, c.h, c.screen, w, h, c.wantW, c.wantH)
		}
	}
}

func TestVideoSizeKeepsBothSizesEven(t *testing.T) {
	for _, w := range []int{100, 200, 333, 640, 1921, 3872} {
		gotW, gotH := VideoSize(w, 217, 1280)
		if gotW%2 != 0 || gotH%2 != 0 {
			t.Errorf("VideoSize(%d, 217, 1280) = %d, %d, want both even", w, gotW, gotH)
		}
	}
}

func TestGalleryListsWallpapers(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.png", "a.JPG", "clip.mp4", "moving.gif", "note.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := Gallery(dir)
	want := []string{"a.JPG", "b.png", "clip.mp4", "moving.gif"}
	if len(got) != len(want) {
		t.Fatalf("Gallery() = %v, want %v", got, want)
	}
	for i, name := range want {
		if filepath.Base(got[i]) != name {
			t.Fatalf("Gallery() order = %v, want %v", got, want)
		}
	}
	if Gallery("") != nil || Gallery(filepath.Join(dir, "missing")) != nil {
		t.Fatal("Gallery on an empty or missing directory should be nil")
	}
}

func TestParseProbeOutput(t *testing.T) {
	out := `width=1920
height=1080
r_frame_rate=30/1
duration=10.000000
nb_frames=300
duration=10.000000
`
	info, err := parseProbeOutput(out)
	if err != nil {
		t.Fatalf("parseProbeOutput: %v", err)
	}
	if info.Width != 1920 || info.Height != 1080 {
		t.Errorf("size = %dx%d, want 1920x1080", info.Width, info.Height)
	}
	if info.Frames != 300 {
		t.Errorf("frames = %d, want 300", info.Frames)
	}
	if info.Duration != 10*time.Second {
		t.Errorf("duration = %v, want 10s", info.Duration)
	}
}

func TestParseProbeOutputWithoutFrameCount(t *testing.T) {
	out := `width=640
height=360
r_frame_rate=25/1
duration=2.000000
duration=2.000000
`
	info, err := parseProbeOutput(out)
	if err != nil {
		t.Fatalf("parseProbeOutput: %v", err)
	}
	if info.Frames != 50 {
		t.Errorf("frames = %d, want 50", info.Frames)
	}
}

func TestParseProbeOutputWithoutVideo(t *testing.T) {
	out := `duration=3.000000
`
	if _, err := parseProbeOutput(out); err == nil {
		t.Error("parseProbeOutput of a file without a video stream should fail")
	}
}

func TestParseRate(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"30/1", 30},
		{"30000/1001", 30000.0 / 1001.0},
		{"24", 24},
		{"0/0", 0},
	}
	for _, c := range cases {
		if got := parseRate(c.in); got != c.want {
			t.Errorf("parseRate(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}
