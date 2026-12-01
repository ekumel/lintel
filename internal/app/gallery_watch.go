//go:build linux

package app

import (
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo"

	"github.com/ekumel/lintel/internal/media"
)

// galleryWatch follows the wallpaper directory while the settings window is
// visible. inotify is used instead of polling so that an in-place overwrite
// of a file is noticed as well.
type galleryWatch struct {
	mu     sync.Mutex
	active bool
	fd     int
	dir    string
	gen    uint64
}

// watchGallery starts watching the directory of the current wallpaper. It is
// a no-op while the settings window is hidden: directory events only matter
// to the gallery.
func (a *App) watchGallery() {
	if !a.settingsVisible() {
		a.stopGalleryWatch()
		return
	}
	cfg := a.config()
	if cfg.Wallpaper.Path == "" {
		a.stopGalleryWatch()
		return
	}
	dir := filepath.Dir(cfg.Wallpaper.Path)

	a.galleryWatch.mu.Lock()
	if a.galleryWatch.active && a.galleryWatch.dir == dir {
		a.galleryWatch.mu.Unlock()
		return
	}
	// Invalidate the previous read loop. It closes its own descriptor when
	// it notices, so the descriptor number is never reused under it.
	a.galleryWatch.active = false
	a.galleryWatch.gen++
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		a.galleryWatch.mu.Unlock()
		return
	}
	mask := uint32(syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_MOVED_FROM |
		syscall.IN_MOVED_TO | syscall.IN_CLOSE_WRITE | syscall.IN_ATTRIB |
		syscall.IN_DELETE_SELF | syscall.IN_MOVE_SELF | syscall.IN_ONLYDIR)
	if _, err := syscall.InotifyAddWatch(fd, dir, mask); err != nil {
		syscall.Close(fd)
		a.galleryWatch.mu.Unlock()
		return
	}
	a.galleryWatch.gen++
	gen := a.galleryWatch.gen
	a.galleryWatch.active = true
	a.galleryWatch.fd = fd
	a.galleryWatch.dir = dir
	a.galleryWatch.mu.Unlock()

	go a.readGalleryEvents(fd, dir, gen)
}

// stopGalleryWatch stops the directory watch, if any. The read loop exits
// when its descriptor is closed.
func (a *App) stopGalleryWatch() {
	a.galleryWatch.mu.Lock()
	defer a.galleryWatch.mu.Unlock()
	if !a.galleryWatch.active {
		return
	}
	// Do not close the descriptor here: the read loop owns it and closes it
	// when it sees the new generation. Closing it from another goroutine
	// would race with a new watch reusing the same descriptor number.
	a.galleryWatch.active = false
	a.galleryWatch.gen++
	a.galleryWatch.fd = 0
	a.galleryWatch.dir = ""
}

// galleryWatchCurrent reports whether the read loop with this generation is
// still the active one for this directory.
func (a *App) galleryWatchCurrent(gen uint64, dir string) bool {
	a.galleryWatch.mu.Lock()
	defer a.galleryWatch.mu.Unlock()
	return a.galleryWatch.active && a.galleryWatch.gen == gen && a.galleryWatch.dir == dir
}

// readGalleryEvents waits for directory events and refreshes the gallery
// after a short quiet period. A rename or a slow copy can produce several
// events; one refresh is enough for all of them.
func (a *App) readGalleryEvents(fd int, dir string, gen uint64) {
	defer syscall.Close(fd)
	buf := make([]byte, 4096)
	const eventSize = syscall.SizeofInotifyEvent
	for {
		if !a.galleryWatchCurrent(gen, dir) {
			return
		}
		// Wait for events with a timeout so the loop can notice that the
		// settings window closed. A blocking read would keep the goroutine
		// around until the next directory change.
		var set syscall.FdSet
		if fd < 0 || fd >= len(set.Bits)*64 {
			return
		}
		set.Bits[fd/64] |= 1 << (uint(fd) % 64)
		tv := syscall.Timeval{Usec: 500000}
		ready, err := syscall.Select(fd+1, &set, nil, nil, &tv)
		if err != nil {
			if err == syscall.EINTR {
				continue
			}
			return
		}
		if ready == 0 {
			continue
		}
		n, err := syscall.Read(fd, buf)
		if err != nil {
			if err == syscall.EINTR || err == syscall.EAGAIN {
				continue
			}
			return
		}
		if n <= 0 {
			return
		}
		touched := make(map[string]bool)
		selfGone := false
		for offset := 0; offset+eventSize <= n; {
			ev := (*syscall.InotifyEvent)(unsafe.Pointer(&buf[offset]))
			next := offset + eventSize + int(ev.Len)
			if next > n {
				break
			}
			if ev.Mask&(syscall.IN_DELETE_SELF|syscall.IN_MOVE_SELF|syscall.IN_IGNORED) != 0 {
				selfGone = true
			}
			if ev.Len > 0 {
				raw := buf[offset+eventSize : next]
				name := strings.TrimRight(string(raw), "\x00")
				if name != "" {
					touched[name] = true
				}
			}
			offset = next
		}
		if len(touched) == 0 && !selfGone {
			continue
		}
		time.Sleep(200 * time.Millisecond)
		mygo.RunOnMain(func() {
			a.refreshGalleryAfterChange(dir, touched)
		})
		if selfGone {
			a.stopGalleryWatch()
			return
		}
	}
}

// refreshGalleryAfterChange rescans the directory and drops the cached
// thumbnails that may have changed. The settings window is redrawn once for
// the whole batch.
func (a *App) refreshGalleryAfterChange(dir string, touched map[string]bool) {
	if !a.settingsVisible() {
		return
	}
	cfg := a.config()
	if cfg.Wallpaper.Path == "" || filepath.Dir(cfg.Wallpaper.Path) != dir {
		return
	}
	paths := sortGallery(media.Gallery(dir), cfg.Wallpaper.SortMode())

	a.mu.Lock()
	a.wpGallery = paths
	a.pruneThumbsLocked(paths)
	for name := range touched {
		key := "path:" + filepath.Join(dir, name)
		delete(a.wpThumbs, key)
		delete(a.thumbPending, key)
		delete(a.thumbTried, key)
	}
	a.mu.Unlock()

	a.invalidate(a.settingsWindow())
}
