package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// The size a video falls back to when ffprobe cannot tell it, and the
// frame rate it plays at then.
const (
	fallbackWidth  = 1280
	fallbackHeight = 720
	fallbackFPS    = 24
)

// videoBuffers is how many frames are held at once. Two are enough to keep
// the decoder busy while a frame is shown; the third lets the decoder read
// ahead of the display.
const videoBuffers = 3

// videoRestarts is how many times ffmpeg may be started again before the
// video is given up on.
const videoRestarts = 3

// errClosed says the video source is closed.
var errClosed = errors.New("media: video source closed")

// ErrClosed says the source was closed, which is a normal end of a wallpaper
// that was replaced.
var ErrClosed = errClosed

// errRestart says the video is played again, from its first frame.
var errRestart = errors.New("media: play the video again")

// A video source is a frame source.
var _ Source = (*VideoSource)(nil)

// VideoOptions are the settings of a video wallpaper.
type VideoOptions struct {
	// Width is the width of the frames, in device pixels; zero keeps the
	// video's own width.
	Width int
	// Height is the height of the screen the frames are shown on, in device
	// pixels; zero keeps the video's own height. It bounds the decoded
	// picture, so that a big video does not cost the memory of every pixel
	// of it.
	Height int
	// MaxFPS caps the rate of the frames; zero keeps the video's own rate.
	MaxFPS int
	// Hardware asks for the GPU to decode and scale the video, when the
	// machine can. The CPU takes over when it cannot.
	Hardware bool
}

// VideoSource is a video decoded by ffmpeg.
//
// The frames come in Y′CbCr, as the decoder gives them: the GPU takes their
// planes as they are, so that showing a frame costs no conversion.
type VideoSource struct {
	path string
	opts VideoOptions

	ctx    context.Context
	cancel context.CancelFunc

	// cmd, pipe, err and done describe the running ffmpeg; mu guards them.
	cmd  *exec.Cmd
	pipe *os.File
	// err collects what the running ffmpeg says about itself.
	err  *safeBuffer
	done chan struct{}

	w, h int
	// frame is how long a frame shows.
	frame time.Duration
	// sourceFPS is the rate the video itself has.
	sourceFPS float64
	// matrix and full tell how the frames' colours are made.
	matrix ui.YUVMatrix
	full   bool

	// free hands out the buffers that are not in use.
	free chan *frameBuf

	// hardware says the GPU decodes the video; fellBack says it could not
	// and the CPU took over.
	hardware bool
	fellBack bool
	// restarts counts the times ffmpeg was started again.
	restarts int

	// readMu lets one frame be read at a time.
	readMu sync.Mutex
	// mu guards the state below.
	mu     sync.Mutex
	closed bool
}

// frameBuf holds the planes of one frame: the luma, then the chroma.
type frameBuf struct {
	luma   []byte
	chroma []byte
}

// OpenVideo starts ffmpeg on path and returns a frame source. The caller
// must Close it. A missing ffmpeg is a normal error, ErrNotFound.
func OpenVideo(ctx context.Context, path string, opts VideoOptions) (*VideoSource, error) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, fmt.Errorf("media: ffmpeg: %w", ErrNotFound)
	}
	// The size, the frame rate and the colours come from ffprobe; without
	// it the video plays at a size that is only a guess.
	w, h := fallbackWidth, fallbackHeight
	fps := float64(fallbackFPS)
	matrix := ui.BT709
	var full bool
	if info, rate, err := probeVideo(ctx, path); err == nil {
		w, h = info.Width, info.Height
		matrix, full = info.Matrix, info.FullRange
		if rate > 0 {
			fps = rate
		}
	}
	// The size the frames come at. The GPU scales the picture for almost
	// nothing, so with it the video is scaled to the screen's own pixels;
	// the CPU pays for every pixel it scales, so without it the video keeps
	// the size it has.
	hardware := opts.Hardware
	if hardware {
		if _, ok := vaapiDevice(); !ok {
			hardware = false
		}
	}
	if hardware {
		w, h = VideoSize(w, h, opts.Width)
	} else {
		w, h = FitSize(w, h, opts.Width)
		w, h = evenSize(w, h)
	}
	// Keep the picture within the budget: a 4K video on a 1440p screen is
	// decoded at 1080p, which is still sharp when the screen scales it, and
	// costs a fraction of the memory and bandwidth.
	if maxW, maxH := videoBudget(opts.Width, opts.Height); maxW > 0 {
		w, h = fitBox(w, h, maxW, maxH)
	}
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("media: %s has no size", path)
	}
	// The frames come at the video's own rate, unless a lower one is asked
	// for.
	sourceFPS := fps
	capped := opts.MaxFPS > 0 && float64(opts.MaxFPS) < sourceFPS
	if capped {
		fps = float64(opts.MaxFPS)
	}

	ctx, cancel := context.WithCancel(ctx)
	v := &VideoSource{
		path:      path,
		opts:      opts,
		ctx:       ctx,
		cancel:    cancel,
		w:         w,
		h:         h,
		frame:     time.Duration(float64(time.Second) / fps),
		sourceFPS: sourceFPS,
		matrix:    matrix,
		full:      full,
		free:      make(chan *frameBuf, videoBuffers),
		hardware:  hardware,
	}
	for i := 0; i < videoBuffers; i++ {
		v.free <- &frameBuf{luma: make([]byte, w*h), chroma: make([]byte, w*h/2)}
	}
	if err := v.startLocked(); err != nil {
		cancel()
		return nil, err
	}
	return v, nil
}

// evenSize rounds a picture's size down to even numbers both ways, as the
// chroma of a video needs.
func evenSize(w, h int) (int, int) {
	if w%2 != 0 {
		w--
	}
	if h%2 != 0 {
		h--
	}
	return w, h
}

// VideoSize returns the size a video of the given size is decoded at for a
// screen of screenWidth device pixels: the screen's own width, and the height
// the video's shape asks for. A video wider than the screen is scaled down, a
// narrower one is scaled up, so that the screen does not have to stretch it
// afterwards. The scale up stops at twice the video's own width, where more
// of it would only cost time and bandwidth.
func VideoSize(w, h, screenWidth int) (int, int) {
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	width := w
	if screenWidth > 0 {
		if screenWidth < w {
			width = screenWidth
		} else if screenWidth <= 2*w {
			width = screenWidth
		}
	}
	height := int(math.Round(float64(h) * float64(width) / float64(w)))
	if height < 2 {
		height = 2
	}
	return evenSize(width, height)
}

// videoBudget is the largest picture a wallpaper video is decoded at. A
// screen up to 1080p gets its own size; a bigger one gets three quarters of
// its width and height, which is 1080p on a 1440p screen and 1620p on a 4K
// one. The decoder still reads the video at its own size, but the frames
// that come back to the shell, and the textures they become, are this much
// smaller.
func videoBudget(screenW, screenH int) (int, int) {
	if screenW <= 0 || screenH <= 0 {
		return 0, 0
	}
	w, h := screenW, screenH
	if w > 1920 {
		w = w * 3 / 4
	}
	if h > 1080 {
		h = h * 3 / 4
	}
	return evenSize(w, h)
}

// fitBox scales a picture down to fit a box, keeping its shape and both
// sizes even.
func fitBox(w, h, maxW, maxH int) (int, int) {
	if w <= 0 || h <= 0 {
		return w, h
	}
	if maxW > 0 && w > maxW {
		h = int(math.Round(float64(h) * float64(maxW) / float64(w)))
		w = maxW
	}
	if maxH > 0 && h > maxH {
		w = int(math.Round(float64(w) * float64(maxH) / float64(h)))
		h = maxH
	}
	return evenSize(w, h)
}

// startLocked runs ffmpeg on the video and opens the pipe its frames come
// from. The caller holds v.mu, or is alone with a fresh source.
func (v *VideoSource) startLocked() error {
	args := []string{"-v", "error", "-nostdin"}
	// The video plays again and again, as a wallpaper does. ffmpeg loops it
	// itself, so that the shell does not have to start it again.
	args = append(args, "-stream_loop", "-1")
	if v.hardware {
		device, ok := vaapiDevice()
		if !ok {
			// The GPU cannot decode videos here: the CPU takes over.
			v.hardware = false
			v.fellBack = true
		} else {
			args = append(args,
				"-hwaccel", "vaapi",
				"-hwaccel_output_format", "vaapi",
				"-vaapi_device", device,
				// One decoder thread keeps the VAAPI surface pool small:
				// the hardware does the decoding, and the pool for each
				// thread used to hold several 4K frames at once.
				"-threads", "1")
		}
	}
	args = append(args, "-i", v.path)
	if filter := v.filterChain(); filter != "" {
		args = append(args, "-vf", filter)
	}
	// A wallpaper has no sound, and decoding the track only costs time.
	args = append(args, "-an", "-f", "rawvideo", "-pix_fmt", "nv12", "-")

	// The child writes into a pipe of its own, so that the frames it has
	// already written are still read after it is over.
	pr, pw, err := os.Pipe()
	if err != nil {
		return fmt.Errorf("media: pipe: %w", err)
	}
	var errBuf safeBuffer
	cmd := exec.CommandContext(v.ctx, "ffmpeg", args...)
	cmd.Stdout = pw
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		pr.Close()
		pw.Close()
		return fmt.Errorf("media: start ffmpeg: %w", err)
	}
	pw.Close() // the child has its own end of the pipe
	done := make(chan struct{})
	v.cmd = cmd
	v.pipe = pr
	v.err = &errBuf
	v.done = done
	go func() {
		// The error is of no use: the frames say what went wrong.
		_ = cmd.Wait()
		close(done)
	}()
	return nil
}

// filterChain is the chain of filters the frames go through.
//
// The GPU scales the picture, and the frames that are not shown are dropped
// after it, so that only the frames that are shown come back to the CPU.
// The CPU drops them before it scales, so that it does less work.
func (v *VideoSource) filterChain() string {
	filters := make([]string, 0, 4)
	capped := v.opts.MaxFPS > 0 && float64(v.opts.MaxFPS) < v.sourceFPS
	if v.hardware {
		filters = append(filters, fmt.Sprintf("scale_vaapi=w=%d:h=%d", v.w, v.h))
		if capped {
			filters = append(filters, fmt.Sprintf("fps=%d", v.opts.MaxFPS))
		}
		filters = append(filters, "hwdownload", "format=nv12")
		return strings.Join(filters, ",")
	}
	if capped {
		filters = append(filters, fmt.Sprintf("fps=%d", v.opts.MaxFPS))
	}
	filters = append(filters, fmt.Sprintf("scale=%d:%d:flags=bilinear", v.w, v.h))
	return strings.Join(filters, ",")
}

// stopLocked ends the running ffmpeg and closes its pipe. The caller holds
// v.mu.
func (v *VideoSource) stopLocked() {
	if v.cmd != nil && v.cmd.Process != nil {
		_ = v.cmd.Process.Kill()
	}
	if v.pipe != nil {
		_ = v.pipe.Close()
	}
	v.cmd = nil
	v.pipe = nil
	v.err = nil
	v.done = nil
}

// Next returns the next frame, in Y′CbCr as the decoder gives it. The frame
// holds the memory of the source's, which Release gives back.
func (v *VideoSource) Next() (Frame, error) {
	v.readMu.Lock()
	defer v.readMu.Unlock()
	buf, err := v.take()
	if err != nil {
		return Frame{}, err
	}
	for {
		v.mu.Lock()
		if v.closed {
			v.mu.Unlock()
			v.put(buf)
			return Frame{}, errClosed
		}
		pipe, errBuf, done := v.pipe, v.err, v.done
		v.mu.Unlock()
		if pipe == nil {
			v.put(buf)
			return Frame{}, errors.New("media: video is not playing")
		}

		if _, err := io.ReadFull(pipe, buf.luma); err != nil {
			rerr := v.readFailed(err, errBuf, done)
			if !errors.Is(rerr, errRestart) {
				v.put(buf)
				return Frame{}, rerr
			}
			continue
		}
		if _, err := io.ReadFull(pipe, buf.chroma); err != nil {
			rerr := v.readFailed(err, errBuf, done)
			if !errors.Is(rerr, errRestart) {
				v.put(buf)
				return Frame{}, rerr
			}
			continue
		}
		v.mu.Lock()
		// The video plays on: a start that worked is not counted against
		// the starts that may follow.
		v.restarts = 0
		v.mu.Unlock()
		return Frame{
			YUV: &ui.YUVImage{
				Format:    ui.NV12,
				Width:     v.w,
				Height:    v.h,
				Planes:    [3][]byte{buf.luma, buf.chroma},
				Strides:   [3]int{v.w, v.w, 0},
				Matrix:    v.matrix,
				FullRange: v.full,
			},
			Duration: v.frame,
			release:  func() { v.put(buf) },
		}, nil
	}
}

// readFailed deals with a frame that could not be read: ffmpeg stopped, so
// the video is played again, with the CPU when the GPU could not do it.
func (v *VideoSource) readFailed(readErr error, errBuf *safeBuffer, done chan struct{}) error {
	if v.isClosed() {
		return errClosed
	}
	if !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		return fmt.Errorf("media: read video frame: %w", readErr)
	}
	// Let ffmpeg finish saying why before the pipe's end is taken for a
	// normal end of the video.
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
	}
	msg := ""
	if errBuf != nil {
		msg = errBuf.String()
	}
	if msg != "" && v.hardware && !v.fellBack {
		// The GPU could not decode the video: the CPU takes over.
		v.hardware = false
		v.fellBack = true
		if err := v.restart(); err != nil {
			return err
		}
		return errRestart
	}
	if msg != "" {
		return fmt.Errorf("media: ffmpeg%s", errText(msg))
	}
	// The video is over, which it should not be: it plays again.
	if err := v.restart(); err != nil {
		return err
	}
	return errRestart
}

// restart plays the video again, from its first frame.
func (v *VideoSource) restart() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return errClosed
	}
	if v.restarts >= videoRestarts {
		return errors.New("media: the video keeps stopping")
	}
	v.restarts++
	v.stopLocked()
	if err := v.startLocked(); err != nil {
		return fmt.Errorf("media: play the video again: %w", err)
	}
	return nil
}

// take takes a buffer for a frame, waiting for one that is free.
func (v *VideoSource) take() (*frameBuf, error) {
	select {
	case buf := <-v.free:
		return buf, nil
	case <-v.ctx.Done():
		return nil, errClosed
	}
}

// put gives a buffer back, so that it can hold another frame.
func (v *VideoSource) put(buf *frameBuf) {
	if buf == nil {
		return
	}
	select {
	case v.free <- buf:
	default:
	}
}

// Close stops ffmpeg. It is safe to call twice.
func (v *VideoSource) Close() error {
	v.mu.Lock()
	if v.closed {
		v.mu.Unlock()
		return nil
	}
	v.closed = true
	v.stopLocked()
	v.mu.Unlock()
	if v.cancel != nil {
		v.cancel()
	}
	return nil
}

// Size returns the pixel size of the frames.
func (v *VideoSource) Size() (w, h int) {
	return v.w, v.h
}

// isClosed reports whether the source is closed.
func (v *VideoSource) isClosed() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.closed
}

// vaapiDevice returns the render node the GPU decodes videos with, and
// whether it can at all: ffmpeg has to know the device, and its driver has
// to be there.
func vaapiDevice() (string, bool) {
	vaapiOnce.Do(func() {
		vaapiNode = findRenderNode()
		vaapiOK = vaapiNode != "" && ffmpegHasVAAPI()
	})
	return vaapiNode, vaapiOK
}

// vaapiOnce guards the lookup of the render node.
var (
	vaapiOnce sync.Once
	vaapiNode string
	vaapiOK   bool
)

// findRenderNode returns the render node of the first card there is.
func findRenderNode() string {
	nodes, err := filepath.Glob("/dev/dri/renderD*")
	if err != nil {
		return ""
	}
	for _, node := range nodes {
		if info, err := os.Stat(node); err == nil && info.Mode()&os.ModeDevice != 0 {
			return node
		}
	}
	return ""
}

// ffmpegHasVAAPI reports whether this ffmpeg can decode videos with the
// GPU. A ffmpeg built without it says so.
func ffmpegHasVAAPI() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-hwaccels").Output()
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) == "vaapi" {
			return true
		}
	}
	return false
}

// safeBuffer collects what a command says about itself while it runs, so
// that a failure can say what went wrong.
type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// maxErrBytes bounds what a command may say, so that a chatty one cannot
// fill the memory.
const maxErrBytes = 8 << 10

// Write keeps what the command says.
func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.buf.Len() >= maxErrBytes {
		return len(p), nil
	}
	return b.buf.Write(p)
}

// String returns what the command said.
func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
