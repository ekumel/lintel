package notify

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ekumel/lintel/internal/logx"
	"github.com/ekumel/lintel/internal/mpris"
)

// The service name and object the desktop notification specification uses.
const (
	Name      = "org.freedesktop.Notifications"
	Path      = "/org/freedesktop/Notifications"
	Interface = Name
)

const (
	queueSize  = 32
	retryDelay = 15 * time.Second
)

// Status is what the settings page shows about the service.
type Status struct {
	Owned bool
	Owner string
	Err   string
}

// Callbacks receive the service's events. Notify and Removed run on the
// server's worker goroutine, never on the bus read goroutine; Status runs
// on the goroutine that maintains the bus connection.
type Callbacks struct {
	Notify  func(Notification)
	Removed func(id uint32)
	Status  func(Status)
}

// Server serves org.freedesktop.Notifications for as long as its context
// lives. It retries the name every 15 seconds while another program owns it.
type Server struct {
	version string
	cb      Callbacks

	mu     sync.Mutex
	nextID uint32
	active map[uint32]bool
	bus    *mpris.Bus
	queue  chan job
}

type job struct {
	n       *Notification
	closeID uint32
	close   bool
}

// NewServer returns a notification service that reports to the callbacks.
func NewServer(version string, cb Callbacks) *Server {
	return &Server{
		version: version,
		cb:      cb,
		active:  make(map[uint32]bool),
		queue:   make(chan job, queueSize),
	}
}

// Start runs the service until the context is cancelled.
func (s *Server) Start(ctx context.Context) {
	go s.work(ctx)
	go s.serve(ctx)
}

// serve owns the bus connection and the well-known name.
func (s *Server) serve(ctx context.Context) {
	for ctx.Err() == nil {
		bus, err := s.connect(ctx)
		if err != nil {
			s.status(Status{Err: err.Error()})
			if !wait(ctx, retryDelay) {
				return
			}
			continue
		}
		bus.SetMethodHandler(s.handle)
		code, err := request(bus, ctx)
		if err != nil {
			_ = bus.Close()
			s.status(Status{Err: err.Error()})
			if !wait(ctx, retryDelay) {
				return
			}
			continue
		}
		if code != 1 && code != 4 {
			owner := ""
			ownerCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			if name, err := bus.GetNameOwner(ownerCtx, Name); err == nil {
				owner = name
			}
			cancel()
			_ = bus.Close()
			s.status(Status{Owner: owner})
			if !wait(ctx, retryDelay) {
				return
			}
			continue
		}
		s.mu.Lock()
		s.bus = bus
		s.mu.Unlock()
		s.status(Status{Owned: true})

		select {
		case <-ctx.Done():
		case <-bus.Done():
		}

		releaseCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, _ = bus.ReleaseName(releaseCtx, Name)
		cancel()
		_ = bus.Close()
		s.mu.Lock()
		if s.bus == bus {
			s.bus = nil
		}
		s.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		s.status(Status{Err: "与会话总线的连接已断开"})
		// The bus went away: reconnect and request the name again.
		continue
	}
}

func (s *Server) connect(ctx context.Context) (*mpris.Bus, error) {
	dialCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	bus, err := mpris.Dial(dialCtx)
	if err != nil {
		return nil, fmt.Errorf("连接会话总线失败：%w", err)
	}
	return bus, nil
}

func request(bus *mpris.Bus, ctx context.Context) (uint32, error) {
	callCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return bus.RequestName(callCtx, Name, 4)
}

func (s *Server) status(st Status) {
	if s.cb.Status != nil {
		s.cb.Status(st)
	}
}

// wait sleeps for d and reports whether the context is still alive.
func wait(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// handle answers a method call. It runs on the bus read goroutine, so it
// only validates arguments, assigns an ID and queues the work.
func (s *Server) handle(m *mpris.Message) (string, []any, error) {
	switch m.Member() {
	case "Notify":
		return s.notify(m.Body())
	case "CloseNotification":
		body := m.Body()
		if len(body) < 1 {
			return "", nil, invalid("CloseNotification 缺少参数")
		}
		id, ok := asUint32(body[0])
		if !ok {
			return "", nil, invalid("CloseNotification 的通知 ID 无效")
		}
		select {
		case s.queue <- job{closeID: id, close: true}:
		default:
		}
		return "", nil, nil
	case "GetCapabilities":
		return "as", []any{[]string{"body", "actions", "icon-static"}}, nil
	case "GetServerInformation":
		return "ssss", []any{"lintel", "ekumel", s.version, "1.2"}, nil
	}
	return "", nil, &mpris.MethodError{
		Name: "org.freedesktop.DBus.Error.UnknownMethod",
		Text: "unknown method " + m.Member(),
	}
}

// notify parses a Notify call and queues it.
func (s *Server) notify(body []any) (string, []any, error) {
	if len(body) < 8 {
		return "", nil, invalid("Notify 参数数量不对")
	}
	appName, ok1 := asString(body[0])
	replaces, ok2 := asUint32(body[1])
	appIcon, ok3 := asString(body[2])
	summary, ok4 := asString(body[3])
	text, ok5 := asString(body[4])
	timeout, ok6 := asInt(body[7])
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
		return "", nil, invalid("Notify 参数类型不对")
	}
	urgency, resident, desktopEntry, imagePath, imageData := parseHints(body[6])
	n := &Notification{
		AppName:      appName,
		AppIcon:      appIcon,
		Summary:      summary,
		Body:         text,
		Actions:      parseActions(body[5]),
		Urgency:      urgency,
		Resident:     resident,
		DesktopEntry: desktopEntry,
		Timeout:      timeout,
		imageData:    imageData,
		imagePath:    imagePath,
	}

	// Assign the ID the spec asks for: reuse replaces_id while it is active.
	s.mu.Lock()
	id := replaces
	fresh := id == 0 || !s.active[id]
	if fresh {
		s.nextID++
		id = s.nextID
	}
	s.mu.Unlock()
	n.ID = id

	select {
	case s.queue <- job{n: n}:
	default:
		return "", nil, &mpris.MethodError{
			Name: "org.freedesktop.DBus.Error.LimitsExceeded",
			Text: "通知队列已满",
		}
	}
	s.mu.Lock()
	s.active[id] = true
	s.mu.Unlock()
	return "u", []any{id}, nil
}

func invalid(text string) error {
	return &mpris.MethodError{Text: text}
}

// work decodes queued notifications away from the bus read goroutine.
func (s *Server) work(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case j := <-s.queue:
			if j.close {
				s.finish(j.closeID, 3)
				continue
			}
			n := j.n
			n.Summary = Clean(n.Summary, 256)
			n.Body = Clean(n.Body, 4096)
			if n.imageData != nil {
				if img, err := imageFromData(n.imageData); err == nil {
					n.Image = img
				}
			} else if n.imagePath != "" {
				if img, err := imageFromPath(n.imagePath); err == nil {
					n.Image = img
				}
			}
			n.imageData = nil
			n.imagePath = ""
			n.Created = time.Now()
			if s.cb.Notify != nil {
				s.cb.Notify(*n)
			}
		}
	}
}

// finish sends NotificationClosed, forgets the ID and tells the UI.
func (s *Server) finish(id, reason uint32) {
	s.mu.Lock()
	if !s.active[id] {
		s.mu.Unlock()
		return
	}
	delete(s.active, id)
	bus := s.bus
	s.mu.Unlock()
	if bus != nil {
		if err := bus.Emit(Path, Interface, "NotificationClosed", "uu", id, reason); err != nil {
			logx.Warnf("lintel: 通知关闭信号: %v", err)
		}
	}
	if s.cb.Removed != nil {
		s.cb.Removed(id)
	}
}

// Close closes a notification on behalf of the shell and sends the reason.
func (s *Server) Close(id, reason uint32) {
	s.mu.Lock()
	if !s.active[id] {
		s.mu.Unlock()
		return
	}
	delete(s.active, id)
	bus := s.bus
	s.mu.Unlock()
	if bus != nil {
		if err := bus.Emit(Path, Interface, "NotificationClosed", "uu", id, reason); err != nil {
			logx.Warnf("lintel: 通知关闭信号: %v", err)
		}
	}
}

// Action reports that the user activated one of a notification's actions.
func (s *Server) Action(id uint32, action string) {
	s.mu.Lock()
	bus := s.bus
	s.mu.Unlock()
	if bus != nil {
		if err := bus.Emit(Path, Interface, "ActionInvoked", "us", id, action); err != nil {
			logx.Warnf("lintel: 通知动作信号: %v", err)
		}
	}
}
