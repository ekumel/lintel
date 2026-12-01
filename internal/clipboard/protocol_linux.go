//go:build linux

package clipboard

// The clipboard history listens to ext_data_control_v1. libwayland-client has
// no C helpers for the protocol, so the interface tables are written by hand
// and requests are sent with wl_proxy_marshal_array_flags.
//
// The connection is deliberately separate from the GDK one: a protocol error
// on this display disables the clipboard module but never takes the shell
// connection down with it.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/ekumel/lintel/internal/logx"
)

// The C structures libwayland reads while marshalling requests.
type (
	wlInterface struct {
		name        *byte
		version     uint32
		methodCount uint32
		methods     unsafe.Pointer
		eventCount  uint32
		events      unsafe.Pointer
	}

	wlMessage struct {
		name      *byte
		signature *byte
		types     unsafe.Pointer
	}

	wlArgument struct {
		value uintptr
	}

	wlRegistryListener struct {
		global       uintptr
		globalRemove uintptr
	}

	wlSeatListener struct {
		capabilities uintptr
		name         uintptr
	}

	wlDeviceListener struct {
		dataOffer        uintptr
		selection        uintptr
		primarySelection uintptr
		finished         uintptr
	}

	wlSourceListener struct {
		send      uintptr
		cancelled uintptr
	}

	wlOfferListener struct {
		offer uintptr
	}
)

const (
	opDisplayGetRegistry = 1
	opRegistryBind       = 0

	opManagerCreateDataSource = 0
	opManagerGetDataDevice    = 1
	opManagerDestroy          = 2

	opDeviceSetSelection        = 0
	opDeviceSetPrimarySelection = 1
	opDeviceDestroy             = 2

	opSourceOffer   = 0
	opSourceDestroy = 1

	opOfferReceive = 0
	opOfferDestroy = 1

	wlMarshalFlagDestroy = 1

	// The first selection after binding describes the clipboard that existed
	// before lintel started. It is not history.
	skipFirstSelection = true

	readTimeout = 2 * time.Second
)

const (
	managerInterfaceName = "ext_data_control_manager_v1"
	deviceInterfaceName  = "ext_data_control_device_v1"
	sourceInterfaceName  = "ext_data_control_source_v1"
	offerInterfaceName   = "ext_data_control_offer_v1"
)

// wlFuncs holds the libwayland-client symbols used by this package.
type wlFuncs struct {
	connect         func(name uintptr) uintptr
	disconnect      func(display uintptr)
	getFD           func(display uintptr) int32
	flush           func(display uintptr) int32
	roundtrip       func(display uintptr) int32
	dispatchPending func(display uintptr) int32
	prepareRead     func(display uintptr) int32
	readEvents      func(display uintptr) int32
	cancelRead      func(display uintptr)
	getRegistry     func(display uintptr) uintptr
	registryBind    func(registry uintptr, name uint32, iface unsafe.Pointer, version uint32) uintptr
	marshalArray    func(proxy uintptr, opcode uint32, iface unsafe.Pointer, version uint32, flags uint32, args unsafe.Pointer) uintptr
	addListener     func(proxy uintptr, implementation unsafe.Pointer, data unsafe.Pointer) int32
	destroyProxy    func(proxy uintptr)
	proxyVersion    func(proxy uintptr) uint32
	registryIface   *wlInterface
	seatIface       *wlInterface
}

func bindWayland() (*wlFuncs, error) {
	lib, err := purego.Dlopen("libwayland-client.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("wayland-client: %w", err)
	}
	f := &wlFuncs{}
	funcs := []struct {
		name string
		dst  any
	}{
		{"wl_display_connect", &f.connect},
		{"wl_display_disconnect", &f.disconnect},
		{"wl_display_get_fd", &f.getFD},
		{"wl_display_flush", &f.flush},
		{"wl_display_roundtrip", &f.roundtrip},
		{"wl_display_dispatch_pending", &f.dispatchPending},
		{"wl_display_prepare_read", &f.prepareRead},
		{"wl_display_read_events", &f.readEvents},
		{"wl_display_cancel_read", &f.cancelRead},
		{"wl_proxy_marshal_array_flags", &f.marshalArray},
		{"wl_proxy_add_listener", &f.addListener},
		{"wl_proxy_destroy", &f.destroyProxy},
		{"wl_proxy_get_version", &f.proxyVersion},
	}
	for _, fn := range funcs {
		addr, err := purego.Dlsym(lib, fn.name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", fn.name, err)
		}
		purego.RegisterFunc(fn.dst, addr)
	}
	for _, sym := range []struct {
		name string
		dst  **wlInterface
	}{
		{"wl_registry_interface", &f.registryIface},
		{"wl_seat_interface", &f.seatIface},
	} {
		addr, err := purego.Dlsym(lib, sym.name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", sym.name, err)
		}
		*sym.dst = (*wlInterface)(ptrFromUintptr(addr))
	}
	return f, nil
}

// ptrFromUintptr turns a C pointer that purego returned as an integer back
// into an unsafe.Pointer. The indirect read keeps go vet from rejecting a
// direct uintptr conversion.
func ptrFromUintptr(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

// cString keeps the NUL-terminated strings that libwayland may still read.
var cStrings [][]byte

func cString(s string) *byte {
	buf := make([]byte, len(s)+1)
	copy(buf, s)
	cStrings = append(cStrings, buf)
	return &buf[0]
}

func cStringValue(addr uintptr) string {
	if addr == 0 {
		return ""
	}
	p := ptrFromUintptr(addr)
	out := make([]byte, 0, 32)
	for i := uintptr(0); ; i++ {
		c := *(*byte)(unsafe.Add(p, i))
		if c == 0 {
			return string(out)
		}
		out = append(out, c)
	}
}

// protocol owns the hand-written interface descriptions.
type protocol struct {
	manager *wlInterface
	device  *wlInterface
	source  *wlInterface
	offer   *wlInterface

	managerMethods []wlMessage
	deviceMethods  []wlMessage
	deviceEvents   []wlMessage
	sourceMethods  []wlMessage
	sourceEvents   []wlMessage
	offerMethods   []wlMessage
	offerEvents    []wlMessage

	// typeTables keep the per-message argument type arrays alive.
	typeTables [][]*wlInterface
}

func newProtocol(seat *wlInterface) *protocol {
	p := &protocol{
		manager: &wlInterface{name: cString(managerInterfaceName), version: 1},
		device:  &wlInterface{name: cString(deviceInterfaceName), version: 1},
		source:  &wlInterface{name: cString(sourceInterfaceName), version: 1},
		offer:   &wlInterface{name: cString(offerInterfaceName), version: 1},
	}

	table := func(args ...*wlInterface) unsafe.Pointer {
		if len(args) == 0 {
			return nil
		}
		p.typeTables = append(p.typeTables, args)
		return unsafe.Pointer(&p.typeTables[len(p.typeTables)-1][0])
	}
	msg := func(name, sig string, types unsafe.Pointer) wlMessage {
		return wlMessage{name: cString(name), signature: cString(sig), types: types}
	}

	p.managerMethods = []wlMessage{
		msg("create_data_source", "n", table(p.source)),
		msg("get_data_device", "no", table(p.device, seat)),
		msg("destroy", "", nil),
	}
	p.deviceMethods = []wlMessage{
		msg("set_selection", "?o", table(p.source)),
		msg("set_primary_selection", "?o", table(p.source)),
		msg("destroy", "", nil),
	}
	p.deviceEvents = []wlMessage{
		msg("data_offer", "n", table(p.offer)),
		msg("selection", "?o", table(p.offer)),
		msg("primary_selection", "?o", table(p.offer)),
		msg("finished", "", nil),
	}
	p.sourceMethods = []wlMessage{
		msg("offer", "s", nil),
		msg("destroy", "", nil),
	}
	p.sourceEvents = []wlMessage{
		msg("send", "sh", nil),
		msg("cancelled", "", nil),
	}
	p.offerMethods = []wlMessage{
		msg("receive", "sh", nil),
		msg("destroy", "", nil),
	}
	p.offerEvents = []wlMessage{
		msg("offer", "s", nil),
	}

	p.manager.methodCount = uint32(len(p.managerMethods))
	p.manager.methods = unsafe.Pointer(&p.managerMethods[0])
	p.device.methodCount = uint32(len(p.deviceMethods))
	p.device.methods = unsafe.Pointer(&p.deviceMethods[0])
	p.device.eventCount = uint32(len(p.deviceEvents))
	p.device.events = unsafe.Pointer(&p.deviceEvents[0])
	p.source.methodCount = uint32(len(p.sourceMethods))
	p.source.methods = unsafe.Pointer(&p.sourceMethods[0])
	p.source.eventCount = uint32(len(p.sourceEvents))
	p.source.events = unsafe.Pointer(&p.sourceEvents[0])
	p.offer.methodCount = uint32(len(p.offerMethods))
	p.offer.methods = unsafe.Pointer(&p.offerMethods[0])
	p.offer.eventCount = uint32(len(p.offerEvents))
	p.offer.events = unsafe.Pointer(&p.offerEvents[0])
	return p
}

// offerState is one ext_data_control_offer_v1 and the MIME types it offered.
type offerState struct {
	proxy    uintptr
	mimes    []string
	listener wlOfferListener
}

// sourceState is one ext_data_control_source_v1 lintel owns.
type sourceState struct {
	m        *wlState
	proxy    uintptr
	data     []byte
	mimes    []string
	listener wlSourceListener
}

// wlState owns the Wayland connection and every proxy on it.
type wlState struct {
	m        *Manager
	funcs    *wlFuncs
	proto    *protocol
	display  uintptr
	registry uintptr
	manager  uintptr
	device   uintptr
	seat     uintptr

	registryListener wlRegistryListener
	seatListener     wlSeatListener
	deviceListener   wlDeviceListener

	offers  map[uintptr]*offerState
	sources map[uintptr]*sourceState

	globals        globals
	firstSelection bool
}

func newWLState(m *Manager) (s *wlState, err error) {
	defer func() {
		if r := recover(); r != nil {
			s = nil
			err = fmt.Errorf("clipboard: %v", r)
		}
	}()

	funcs, err := bindWayland()
	if err != nil {
		return nil, err
	}
	display := funcs.connect(0)
	if display == 0 {
		return nil, errors.New("clipboard: cannot connect to the Wayland display")
	}
	s = &wlState{
		m:              m,
		funcs:          funcs,
		proto:          newProtocol(funcs.seatIface),
		display:        display,
		offers:         make(map[uintptr]*offerState),
		sources:        make(map[uintptr]*sourceState),
		firstSelection: skipFirstSelection,
	}
	if err := s.bind(); err != nil {
		funcs.disconnect(display)
		return nil, err
	}
	return s, nil
}

func (s *wlState) bind() error {
	s.registry = s.marshal(s.display, opDisplayGetRegistry, s.funcs.registryIface, s.funcs.proxyVersion(s.display), 0, []wlArgument{{}})
	if s.registry == 0 {
		return errors.New("clipboard: no registry")
	}
	s.registryListener.global = purego.NewCallback(clipboardRegistryGlobal)
	s.registryListener.globalRemove = purego.NewCallback(clipboardRegistryRemove)
	if s.funcs.addListener(s.registry, unsafe.Pointer(&s.registryListener), unsafe.Pointer(s)) != 0 {
		return errors.New("clipboard: registry listener failed")
	}
	if s.funcs.roundtrip(s.display) < 0 {
		return errors.New("clipboard: registry roundtrip failed")
	}

	g := globalsFor(s)
	managerName, managerVersion := g.managerName, g.managerVersion
	if managerName == 0 {
		return errors.New("clipboard: compositor has no ext_data_control_manager_v1")
	}
	seatName, seatVersion := g.seatName, g.seatVersion
	if seatName == 0 {
		return errors.New("clipboard: compositor has no wl_seat")
	}

	s.manager = s.bindGlobal(managerName, managerInterfaceName, s.proto.manager, minVersion(managerVersion, 1))
	if s.manager == 0 {
		return errors.New("clipboard: cannot bind the data control manager")
	}
	s.seat = s.bindGlobal(seatName, "wl_seat", s.funcs.seatIface, minVersion(seatVersion, 1))
	if s.seat == 0 {
		return errors.New("clipboard: cannot bind the seat")
	}
	s.seatListener.capabilities = purego.NewCallback(clipboardSeatCapabilities)
	s.seatListener.name = purego.NewCallback(clipboardSeatName)
	if s.funcs.addListener(s.seat, unsafe.Pointer(&s.seatListener), unsafe.Pointer(s)) != 0 {
		return errors.New("clipboard: seat listener failed")
	}

	s.device = s.marshal(s.manager, opManagerGetDataDevice, s.proto.device, s.funcs.proxyVersion(s.manager), 0, []wlArgument{{}, {value: s.seat}})
	if s.device == 0 {
		return errors.New("clipboard: cannot get the data device")
	}
	s.deviceListener.dataOffer = purego.NewCallback(clipboardDataOffer)
	s.deviceListener.selection = purego.NewCallback(clipboardSelection)
	s.deviceListener.primarySelection = purego.NewCallback(clipboardPrimarySelection)
	s.deviceListener.finished = purego.NewCallback(clipboardDeviceFinished)
	if s.funcs.addListener(s.device, unsafe.Pointer(&s.deviceListener), unsafe.Pointer(s)) != 0 {
		return errors.New("clipboard: device listener failed")
	}
	if s.funcs.roundtrip(s.display) < 0 {
		return errors.New("clipboard: device roundtrip failed")
	}
	return nil
}

// bindGlobal sends wl_registry.bind. The request has a new_id argument, so
// the target interface is passed to the marshaler rather than in the type
// table.
func (s *wlState) bindGlobal(name uint32, ifaceName string, iface *wlInterface, version uint32) uintptr {
	return s.marshal(s.registry, opRegistryBind, iface, version, 0, []wlArgument{
		{value: uintptr(name)},
		{value: uintptr(unsafe.Pointer(cString(ifaceName)))},
		{value: uintptr(version)},
		{},
	})
}

func minVersion(want, have uint32) uint32 {
	if have < want {
		return have
	}
	return want
}

func (s *wlState) marshal(proxy uintptr, opcode uint32, iface *wlInterface, version uint32, flags uint32, args []wlArgument) uintptr {
	var argPtr unsafe.Pointer
	if len(args) > 0 {
		argPtr = unsafe.Pointer(&args[0])
	}
	var ifacePtr unsafe.Pointer
	if iface != nil {
		ifacePtr = unsafe.Pointer(iface)
	}
	res := s.funcs.marshalArray(proxy, opcode, ifacePtr, version, flags, argPtr)
	runtime.KeepAlive(args)
	return res
}

// flush pushes buffered requests and, importantly, any fd arguments to the
// compositor. The caller must not close a passed fd before this returns.
func (s *wlState) flush() error {
	for i := 0; i < 100; i++ {
		if s.funcs.flush(s.display) >= 0 {
			return nil
		}
		time.Sleep(2 * time.Millisecond)
	}
	return errors.New("clipboard: wayland flush failed")
}

func (s *wlState) run() {
	defer func() {
		s.funcs.disconnect(s.display)
		close(s.m.stopped)
	}()
	fd := int(s.funcs.getFD(s.display))
	for {
		select {
		case <-s.m.done:
			return
		default:
		}
		if s.funcs.dispatchPending(s.display) < 0 {
			logx.Warnf("lintel: 剪贴板事件处理失败")
			return
		}
		_ = s.flush()
		if s.handleCommand() {
			continue
		}
		if s.funcs.prepareRead(s.display) < 0 {
			return
		}
		if waitReadable(fd, 50*time.Millisecond) {
			if s.funcs.readEvents(s.display) < 0 {
				logx.Warnf("lintel: 剪贴板连接断开")
				return
			}
		} else {
			s.funcs.cancelRead(s.display)
		}
	}
}

func (s *wlState) handleCommand() bool {
	select {
	case cmd := <-s.m.cmd:
		err := s.setSelection(cmd.data, cmd.mime)
		cmd.done <- err
		return true
	default:
		return false
	}
}

// setSelection makes lintel the clipboard owner. The source stays alive
// until the compositor sends cancelled.
func (s *wlState) setSelection(data []byte, mime string) error {
	kind := KindForMIME(mime)
	mimes := OfferMIMEs(mime, kind)
	src := s.marshal(s.manager, opManagerCreateDataSource, s.proto.source, s.funcs.proxyVersion(s.manager), 0, []wlArgument{{}})
	if src == 0 {
		return errors.New("clipboard: cannot create a data source")
	}
	st := &sourceState{m: s, proxy: src, data: data, mimes: mimes}
	st.listener.send = purego.NewCallback(clipboardSourceSend)
	st.listener.cancelled = purego.NewCallback(clipboardSourceCancelled)
	if s.funcs.addListener(src, unsafe.Pointer(&st.listener), unsafe.Pointer(st)) != 0 {
		return errors.New("clipboard: source listener failed")
	}
	s.sources[src] = st
	for _, m := range mimes {
		s.marshal(src, opSourceOffer, nil, s.funcs.proxyVersion(src), 0, []wlArgument{{value: uintptr(unsafe.Pointer(cString(m)))}})
	}
	s.marshal(s.device, opDeviceSetSelection, nil, s.funcs.proxyVersion(s.device), 0, []wlArgument{{value: src}})
	if err := s.flush(); err != nil {
		return err
	}
	return nil
}

// receive asks an offer for one MIME type and starts the reader goroutine.
func (s *wlState) receive(offer uintptr, mime string) {
	r, w, err := os.Pipe()
	if err != nil {
		logx.Warnf("lintel: 剪贴板 pipe: %v", err)
		return
	}
	s.marshal(offer, opOfferReceive, nil, s.funcs.proxyVersion(offer), 0, []wlArgument{
		{value: uintptr(unsafe.Pointer(cString(mime)))},
		{value: w.Fd()},
	})
	// libwayland buffers the fd until the request is flushed, so the write
	// end must stay open until then.
	if err := s.flush(); err != nil {
		w.Close()
		r.Close()
		logx.Warnf("lintel: 剪贴板读取: %v", err)
		return
	}
	w.Close()
	go s.readOffer(r, mime)
}

func (s *wlState) readOffer(r *os.File, mime string) {
	defer r.Close()
	if err := r.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
		logx.Debugf("lintel: 剪贴板 deadline: %v", err)
	}
	kind := KindForMIME(mime)
	limit := int64(MaxEntrySize(kind))
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		logx.Warnf("lintel: 读取剪贴板: %v", err)
		return
	}
	if int64(len(data)) > limit {
		logx.Warnf("lintel: 剪贴板内容超过 %s 上限", FormatSize(int(limit)))
		return
	}
	if len(data) == 0 {
		return
	}
	s.m.add(kind, mime, data)
}

func (s *wlState) writeFD(fd int32, data []byte) {
	f := os.NewFile(uintptr(fd), "lintel-clipboard-send")
	if f == nil {
		return
	}
	defer f.Close()
	_ = f.SetWriteDeadline(time.Now().Add(readTimeout))
	if _, err := f.Write(data); err != nil {
		logx.Debugf("lintel: 写入剪贴板: %v", err)
	}
}

func (s *wlState) destroyOffer(proxy uintptr) {
	if proxy == 0 {
		return
	}
	delete(s.offers, proxy)
	s.marshal(proxy, opOfferDestroy, nil, s.funcs.proxyVersion(proxy), wlMarshalFlagDestroy, nil)
}

func (s *wlState) destroySource(proxy uintptr) {
	if proxy == 0 {
		return
	}
	delete(s.sources, proxy)
	s.marshal(proxy, opSourceDestroy, nil, s.funcs.proxyVersion(proxy), wlMarshalFlagDestroy, nil)
}

func (s *wlState) cleanupOffers(keep uintptr) {
	for proxy := range s.offers {
		if proxy != keep {
			s.destroyOffer(proxy)
		}
	}
}

// globalsFor keeps the registry result on the state. The registry listener
// writes it before the roundtrip returns.
type globals struct {
	managerName, managerVersion uint32
	seatName, seatVersion       uint32
}

func globalsFor(s *wlState) *globals {
	return &s.globals
}

func clipboardRegistryGlobal(data uintptr, registry uintptr, name uint32, iface uintptr, version uint32) {
	s := (*wlState)(ptrFromUintptr(data))
	if s == nil {
		return
	}
	g := globalsFor(s)
	nameStr := cStringValue(iface)
	switch nameStr {
	case managerInterfaceName:
		g.managerName, g.managerVersion = name, version
	case "wl_seat":
		g.seatName, g.seatVersion = name, version
	}
}

func clipboardRegistryRemove(data uintptr, registry uintptr, name uint32) {}

func clipboardSeatCapabilities(data uintptr, seat uintptr, caps uint32) {}

func clipboardSeatName(data uintptr, seat uintptr, name uintptr) {}

func clipboardDataOffer(data uintptr, device uintptr, id uintptr) {
	s := (*wlState)(ptrFromUintptr(data))
	if s == nil || id == 0 {
		return
	}
	st := &offerState{proxy: id}
	st.listener.offer = purego.NewCallback(clipboardOfferMIME)
	s.offers[id] = st
	if s.funcs.addListener(id, unsafe.Pointer(&st.listener), unsafe.Pointer(st)) != 0 {
		delete(s.offers, id)
	}
}

func clipboardOfferMIME(data uintptr, offer uintptr, mime uintptr) {
	st := (*offerState)(ptrFromUintptr(data))
	if st == nil {
		return
	}
	st.mimes = append(st.mimes, cStringValue(mime))
}

func clipboardSelection(data uintptr, device uintptr, id uintptr) {
	s := (*wlState)(ptrFromUintptr(data))
	if s == nil {
		return
	}
	if s.firstSelection {
		s.firstSelection = false
		s.destroyOffer(id)
		return
	}
	if id == 0 {
		return
	}
	st := s.offers[id]
	if st == nil {
		return
	}
	offers := append([]string(nil), st.mimes...)
	if Sensitive(offers) {
		logx.Debugf("lintel: 跳过敏感剪贴板内容")
		s.destroyOffer(id)
		return
	}
	mime, ok := ChooseMIME(offers)
	if !ok {
		s.destroyOffer(id)
		return
	}
	s.receive(id, mime)
	s.destroyOffer(id)
	s.cleanupOffers(0)
}

func clipboardPrimarySelection(data uintptr, device uintptr, id uintptr) {
	// Primary selection is not clipboard history; only free the offer.
	s := (*wlState)(ptrFromUintptr(data))
	if s != nil {
		s.destroyOffer(id)
	}
}

func clipboardDeviceFinished(data uintptr, device uintptr) {
	logx.Warnf("lintel: 剪贴板设备已结束")
}

func clipboardSourceSend(data uintptr, source uintptr, mime uintptr, fd int32) {
	st := (*sourceState)(ptrFromUintptr(data))
	if st == nil {
		_ = syscall.Close(int(fd))
		return
	}
	go st.writeSource(fd, cStringValue(mime))
}

func clipboardSourceCancelled(data uintptr, source uintptr) {
	st := (*sourceState)(ptrFromUintptr(data))
	if st == nil {
		return
	}
	if st.m != nil {
		st.m.destroySource(source)
	}
}

func (st *sourceState) writeSource(fd int32, mime string) {
	ok := false
	for _, m := range st.mimes {
		if m == mime {
			ok = true
			break
		}
	}
	f := os.NewFile(uintptr(fd), "lintel-clipboard-source")
	if f == nil {
		return
	}
	defer f.Close()
	if !ok {
		return
	}
	_ = f.SetWriteDeadline(time.Now().Add(readTimeout))
	if _, err := f.Write(st.data); err != nil {
		logx.Debugf("lintel: 剪贴板 source 写入: %v", err)
	}
}

// waitReadable waits for fd to become readable. Wayland display fds are
// small; select's fd limit is therefore not a practical restriction here.
func waitReadable(fd int, timeout time.Duration) bool {
	if fd < 0 {
		return false
	}
	var set syscall.FdSet
	set.Bits[fd/64] |= 1 << (uint(fd) % 64)
	tv := syscall.NsecToTimeval(timeout.Nanoseconds())
	n, err := syscall.Select(fd+1, &set, nil, nil, &tv)
	return err == nil && n > 0
}
