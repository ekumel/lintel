package app

import (
	"math"
	"strings"
	"time"

	"github.com/ekumel/lintel/internal/logx"
	"github.com/ekumel/lintel/internal/settings"
)

// barAddPopover returns the persistent open flag for one add-widget popover.
// ui.Popover writes back to this pointer when it closes.
func (a *App) barAddPopover(key string) *bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.barAddOpen == nil {
		a.barAddOpen = make(map[string]*bool)
	}
	open, ok := a.barAddOpen[key]
	if !ok {
		open = new(bool)
		a.barAddOpen[key] = open
	}
	return open
}

func (a *App) barDeleteArmed(id string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.barDeleteID == id && !a.barDeleteTill.IsZero() && time.Now().Before(a.barDeleteTill)
}

// barRenameState returns the persistent open flag and the draft of one bar's
// rename popover. The draft lives here, not in the build, so the input keeps
// its text across redraws.
func (a *App) barRenameState(id string) (*bool, *string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.barRenameStateLocked(id)
}

func (a *App) barRenameStateLocked(id string) (*bool, *string) {
	if a.barRenameOpen == nil {
		a.barRenameOpen = make(map[string]*bool)
	}
	if a.barRenameDraft == nil {
		a.barRenameDraft = make(map[string]*string)
	}
	open, ok := a.barRenameOpen[id]
	if !ok {
		open = new(bool)
		a.barRenameOpen[id] = open
	}
	draft, ok := a.barRenameDraft[id]
	if !ok {
		value := ""
		draft = &value
		a.barRenameDraft[id] = draft
	}
	return open, draft
}

// beginBarRename opens one rename popover with the current name and closes
// any other rename editor, so only one of them is on screen.
func (a *App) beginBarRename(id, name string) {
	a.mu.Lock()
	for _, open := range a.barRenameOpen {
		*open = false
	}
	open, draft := a.barRenameStateLocked(id)
	*open = true
	*draft = name
	a.mu.Unlock()
	a.invalidate(a.settingsWindow())
}

// closeBarRename dismisses the rename popover without touching the name.
func (a *App) closeBarRename(id string) {
	open, _ := a.barRenameState(id)
	*open = false
	a.invalidate(a.settingsWindow())
}

// commitBarRename stores the trimmed draft. An empty name falls back to the
// numbered label the list shows for unnamed bars.
func (a *App) commitBarRename(id string) {
	open, draft := a.barRenameState(id)
	name := strings.TrimSpace(*draft)
	*open = false
	a.setBarName(id, name)
}

// setBarName stores a display name, capped at the list's width.
func (a *App) setBarName(id, name string) {
	name = strings.TrimSpace(name)
	if runes := []rune(name); len(runes) > settings.MaxBarNameRunes {
		name = string(runes[:settings.MaxBarNameRunes])
	}
	a.updateBar(id, func(b *settings.Bar) { b.Name = name })
}

// addBar appends an empty bar on the left edge.
func (a *App) addBar() {
	a.mu.Lock()
	if len(a.cfg.Bars) >= settings.MaxBars {
		a.mu.Unlock()
		return
	}
	a.cfg.Bars = append(a.cfg.Bars, settings.Bar{
		ID:             settings.NextBarID(a.cfg.Bars),
		Position:       settings.BarLeft,
		Opacity:        1,
		Widgets:        make([]settings.Widget, 0),
		Layout:         settings.LayoutStretch,
		Gap:            settings.DefaultBarGap,
		GapStartFollow: true,
		GapEndFollow:   true,
	})
	a.mu.Unlock()
	a.saveSettings()
	a.syncBars()
	a.invalidateBars()
	a.invalidate(a.settingsWindow())
}

// removeBar requires two clicks. The first arms the delete for four seconds;
// the second removes the bar. An empty non-nil slice is stored so zero bars
// survives a reload.
func (a *App) removeBar(id string) {
	now := time.Now()
	a.mu.Lock()
	if a.barDeleteID == id && !a.barDeleteTill.IsZero() && now.Before(a.barDeleteTill) {
		next := make([]settings.Bar, 0, len(a.cfg.Bars))
		for _, b := range a.cfg.Bars {
			if b.ID != id {
				next = append(next, b)
			}
		}
		a.cfg.Bars = next
		a.barDeleteID = ""
		a.barDeleteTill = time.Time{}
		// The bar ID can be reused by the next add; drop the popover state so
		// the new bar does not inherit it.
		delete(a.barRenameOpen, id)
		delete(a.barRenameDraft, id)
		a.mu.Unlock()
		a.saveSettings()
		a.syncBars()
		a.invalidateBars()
		a.invalidate(a.settingsWindow())
		a.hideClockPopFor(id, "")
		a.hideControlPopFor(id, "")
		return
	}
	a.barDeleteID = id
	a.barDeleteTill = now.Add(4 * time.Second)
	a.mu.Unlock()
	a.invalidate(a.settingsWindow())
}

// updateBar mutates one bar and republishes both the bar surfaces and the
// settings view. It is the common path for position and appearance changes.
//
// The file is written by the next tick, not here: a dragged slider changes
// the bar on every frame and must not write the file on every frame.
func (a *App) updateBar(id string, mutate func(*settings.Bar)) {
	a.mu.Lock()
	for i := range a.cfg.Bars {
		if a.cfg.Bars[i].ID == id {
			mutate(&a.cfg.Bars[i])
			break
		}
	}
	a.cfgDirty = true
	a.mu.Unlock()
	a.syncBars()
	a.invalidateBars()
	a.invalidate(a.settingsWindow())
}

func (a *App) setBarPosition(id string, pos settings.BarPosition) {
	a.updateBar(id, func(b *settings.Bar) { b.Position = pos })
}

func (a *App) setBarEnabled(id string, on bool) {
	a.updateBar(id, func(b *settings.Bar) { b.SetEnabled(on) })
}

func (a *App) setBarReserveSpace(id string, on bool) {
	a.updateBar(id, func(b *settings.Bar) { b.SetReserveSpace(on) })
}

func (a *App) setBarAutoHide(id string, mode string) {
	a.updateBar(id, func(b *settings.Bar) { b.AutoHide = mode })
}

func (a *App) setBarLayer(id string, layer string) {
	a.updateBar(id, func(b *settings.Bar) { b.Layer = layer })
}

func (a *App) setBarOpacity(id string, opacity float64) {
	a.updateBar(id, func(b *settings.Bar) {
		b.Opacity = opacity
		if b.Opacity <= 0 {
			b.Opacity = 0.1
		}
		if b.Opacity > 1 {
			b.Opacity = 1
		}
	})
}

// setBarWidth changes how thick the bar is, in DIP.
func (a *App) setBarWidth(id string, width int) {
	a.updateBar(id, func(b *settings.Bar) {
		b.Width = width
		if b.Width < settings.MinBarWidth {
			b.Width = settings.MinBarWidth
		}
		if b.Width > settings.MaxBarWidth {
			b.Width = settings.MaxBarWidth
		}
		if b.WidgetSize > b.Width {
			b.WidgetSize = b.Width
		}
	})
}

// setBarWidgetSize changes the square a widget is laid out in. It never
// exceeds the bar thickness.
func (a *App) setBarWidgetSize(id string, size int) {
	a.updateBar(id, func(b *settings.Bar) {
		b.WidgetSize = size
		if b.WidgetSize < settings.MinWidgetSize {
			b.WidgetSize = settings.MinWidgetSize
		}
		if b.WidgetSize > settings.MaxWidgetSize {
			b.WidgetSize = settings.MaxWidgetSize
		}
		if b.WidgetSize > b.BarWidth() {
			b.WidgetSize = b.BarWidth()
		}
	})
}

// setBarWidgetBorderWidth sets the thickness of the outline around a widget.
func (a *App) setBarWidgetBorderWidth(id string, width float32) {
	a.updateBar(id, func(b *settings.Bar) {
		b.WidgetBorderWidth = float32(math.Round(float64(width)))
		if b.WidgetBorderWidth < settings.MinWidgetBorderWidth {
			b.WidgetBorderWidth = settings.MinWidgetBorderWidth
		}
		if b.WidgetBorderWidth > settings.MaxWidgetBorderWidth {
			b.WidgetBorderWidth = settings.MaxWidgetBorderWidth
		}
	})
}

// setBarWidgetBorderColor sets the colour role of the widget outline.
func (a *App) setBarWidgetBorderColor(id string, color string) {
	a.updateBar(id, func(b *settings.Bar) { b.WidgetBorderColor = color })
}

func (a *App) setBarWidgetCapsule(id string, on bool) {
	a.updateBar(id, func(b *settings.Bar) { b.WidgetCapsule = on })
}

// setBarWidgetCapsuleOpacity sets the opacity of the capsule around a widget.
func (a *App) setBarWidgetCapsuleOpacity(id string, opacity float64) {
	a.updateBar(id, func(b *settings.Bar) {
		if opacity < settings.MinWidgetCapsuleOpacity {
			opacity = settings.MinWidgetCapsuleOpacity
		}
		if opacity > 1 {
			opacity = 1
		}
		b.WidgetCapsuleOpacity = opacity
	})
}

// setBarShadowSize sets the blur radius of the bar shadow. A size of zero
// draws no shadow at all.
func (a *App) setBarShadowSize(id string, size int) {
	a.updateBar(id, func(b *settings.Bar) {
		b.ShadowSize = size
		if b.ShadowSize < 0 {
			b.ShadowSize = 0
		}
		if b.ShadowSize > settings.MaxBarShadowSize {
			b.ShadowSize = settings.MaxBarShadowSize
		}
	})
}

// setBarShadowColor sets the colour role of the bar shadow.
func (a *App) setBarShadowColor(id string, color string) {
	a.updateBar(id, func(b *settings.Bar) { b.ShadowColor = color })
}

func (a *App) setBarBorderColor(id string, color string) {
	a.updateBar(id, func(b *settings.Bar) { b.BorderColor = color })
}

// setBarRadius sets the global corner radius of the bar. Every corner that
// does not override it follows.
func (a *App) setBarRadius(id string, radius int) {
	a.updateBar(id, func(b *settings.Bar) {
		b.Radius = radius
		if b.Radius < 0 {
			b.Radius = 0
		}
		if b.Radius > settings.MaxBarCorner {
			b.Radius = settings.MaxBarCorner
		}
	})
}

// setBarBorderWidth sets the width of the bar's outline.
func (a *App) setBarBorderWidth(id string, width float32) {
	a.updateBar(id, func(b *settings.Bar) {
		b.BorderWidth = float32(math.Round(float64(width)))
		if b.BorderWidth < 0 {
			b.BorderWidth = 0
		}
		if b.BorderWidth > settings.MaxBarBorderWidth {
			b.BorderWidth = settings.MaxBarBorderWidth
		}
	})
}

// setBarOffset changes the distance in DIP between the bar and the screen
// edge it is attached to.
func (a *App) setBarOffset(id string, offset int) {
	a.updateBar(id, func(b *settings.Bar) {
		b.Offset = offset
		if b.Offset < 0 {
			b.Offset = 0
		}
		if b.Offset > settings.MaxBarOffset {
			b.Offset = settings.MaxBarOffset
		}
	})
}

// setBarLayout changes how the bar spreads its three widget sections.
func (a *App) setBarLayout(id string, layout string) {
	a.updateBar(id, func(b *settings.Bar) { b.Layout = layout })
}

// setBarGap changes the blank space between the sections, in DIP. Every gap
// that follows takes this value.
func (a *App) setBarGap(id string, gap int) {
	a.updateBar(id, func(b *settings.Bar) {
		b.Gap = gap
		if b.Gap < 0 {
			b.Gap = 0
		}
		if b.Gap > settings.MaxBarGap {
			b.Gap = settings.MaxBarGap
		}
	})
}

// setBarGapStart changes the distance between the start and the center
// section. A gap that is moved by hand stops following the blank space.
func (a *App) setBarGapStart(id string, gap int) {
	a.updateBar(id, func(b *settings.Bar) {
		b.GapStart = gap
		b.GapStartFollow = false
		if b.GapStart < 0 {
			b.GapStart = 0
		}
		if b.GapStart > settings.MaxBarGap {
			b.GapStart = settings.MaxBarGap
		}
	})
}

// setBarGapEnd changes the distance between the center and the end section.
// A gap that is moved by hand stops following the blank space.
func (a *App) setBarGapEnd(id string, gap int) {
	a.updateBar(id, func(b *settings.Bar) {
		b.GapEnd = gap
		b.GapEndFollow = false
		if b.GapEnd < 0 {
			b.GapEnd = 0
		}
		if b.GapEnd > settings.MaxBarGap {
			b.GapEnd = settings.MaxBarGap
		}
	})
}

// setBarGapStartFollow puts the start gap under the blank space again. The
// value keeps the blank space either way, so turning the switch off freezes
// the gap where it is instead of jumping to zero.
func (a *App) setBarGapStartFollow(id string, on bool) {
	a.updateBar(id, func(b *settings.Bar) {
		b.GapStartFollow = on
		b.GapStart = b.Gap
	})
}

// setBarGapEndFollow puts the end gap under the blank space again. The value
// keeps the blank space either way, so turning the switch off freezes the gap
// where it is instead of jumping to zero.
func (a *App) setBarGapEndFollow(id string, on bool) {
	a.updateBar(id, func(b *settings.Bar) {
		b.GapEndFollow = on
		b.GapEnd = b.Gap
	})
}

// cornerPtr returns the pointer to one corner override. The index order is
// top-left, top-right, bottom-right, bottom-left, matching BarCorners.
func cornerPtr(b *settings.Bar, corner int) *int {
	switch corner {
	case 0:
		return &b.Corners.TopLeft
	case 1:
		return &b.Corners.TopRight
	case 2:
		return &b.Corners.BottomRight
	default:
		return &b.Corners.BottomLeft
	}
}

// setBarCorner adjusts one corner override by delta. A corner that follows
// the global radius starts from it, so the first step is visible.
func (a *App) setBarCorner(id string, corner, delta int) {
	a.updateBar(id, func(b *settings.Bar) {
		p := cornerPtr(b, corner)
		if *p == settings.BarCornerInherit {
			*p = b.CornerRadius(corner)
		}
		*p += delta
		if *p < 0 {
			*p = 0
		}
		if *p > settings.MaxBarCorner {
			*p = settings.MaxBarCorner
		}
	})
}

// setBarCornerFollow toggles a corner between following the global radius
// and keeping its own value.
func (a *App) setBarCornerFollow(id string, corner int) {
	a.updateBar(id, func(b *settings.Bar) {
		p := cornerPtr(b, corner)
		if *p == settings.BarCornerInherit {
			*p = b.Radius
			return
		}
		*p = settings.BarCornerInherit
	})
}

// selectBar remembers which bar the settings pages edit.
func (a *App) selectBar(id string) {
	a.mu.Lock()
	changed := a.selectedBar != id
	a.selectedBar = id
	a.mu.Unlock()
	if changed {
		a.invalidate(a.settingsWindow())
	}
}

// selectedBarID returns the bar the pages edit: the chosen one, or the
// first bar when the choice is gone.
func (a *App) selectedBarID(cfg settings.Settings) string {
	a.mu.RLock()
	chosen := a.selectedBar
	a.mu.RUnlock()
	for _, b := range cfg.Bars {
		if b.ID == chosen {
			return chosen
		}
	}
	if len(cfg.Bars) > 0 {
		return cfg.Bars[0].ID
	}
	return ""
}

// barSliderValue returns the live value of one slider. The pointer outlives
// the build, because MyGo binds it to the widget, and it follows the stored
// configuration whenever the configuration changed elsewhere.
//
// The second result tells whether the user moved the slider.
func (a *App) barSliderValue(key string, configValue float64) (*float64, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.barSliders == nil {
		a.barSliders = make(map[string]*float64)
		a.barSliderSaved = make(map[string]float64)
	}
	ptr, ok := a.barSliders[key]
	if !ok {
		value := configValue
		ptr = &value
		a.barSliders[key] = ptr
		a.barSliderSaved[key] = configValue
		return ptr, false
	}
	if a.barSliderSaved[key] != configValue {
		// The configuration changed elsewhere, so it leads again.
		*ptr = configValue
		a.barSliderSaved[key] = configValue
		return ptr, false
	}
	return ptr, *ptr != configValue
}

// barSliderSavedValue records the value the configuration now holds, so the
// next build does not read the slider as changed.
func (a *App) barSliderSavedValue(key string, value float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.barSliderSaved == nil {
		a.barSliderSaved = make(map[string]float64)
	}
	a.barSliderSaved[key] = value
}

// barSelectValue returns the live value of one drop-down, following the
// stored configuration when it changed elsewhere.
func (a *App) barSelectValue(key, configValue string) (*string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.barSelects == nil {
		a.barSelects = make(map[string]*string)
		a.barSelectSaved = make(map[string]string)
	}
	ptr, ok := a.barSelects[key]
	if !ok {
		value := configValue
		ptr = &value
		a.barSelects[key] = ptr
		a.barSelectSaved[key] = configValue
		return ptr, false
	}
	if a.barSelectSaved[key] != configValue {
		*ptr = configValue
		a.barSelectSaved[key] = configValue
		return ptr, false
	}
	return ptr, *ptr != configValue
}

// barSelectSavedValue records the value the configuration now holds.
func (a *App) barSelectSavedValue(key, value string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.barSelectSaved == nil {
		a.barSelectSaved = make(map[string]string)
	}
	a.barSelectSaved[key] = value
}

// barSelectFlag returns the persistent open flag of one drop-down.
func (a *App) barSelectFlag(key string) *bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.barSelectOpen == nil {
		a.barSelectOpen = make(map[string]*bool)
	}
	open, ok := a.barSelectOpen[key]
	if !ok {
		open = new(bool)
		a.barSelectOpen[key] = open
	}
	return open
}

func (a *App) addWidget(barID string, section settings.BarSection, kind settings.WidgetKind) {
	if _, ok := widgetDefFor(kind); !ok {
		return
	}
	a.mu.Lock()
	for i := range a.cfg.Bars {
		b := &a.cfg.Bars[i]
		if b.ID != barID || len(b.Widgets) >= settings.MaxWidgetsPerBar {
			continue
		}
		w := settings.Widget{
			ID:      settings.NextWidgetID(b.Widgets),
			Kind:    kind,
			Section: section,
		}
		if settings.Configurable(kind) {
			// A configurable widget starts with its own copy of the
			// global preferences, so it looks like the one it replaces.
			w.Settings = true
			w.Config.Clock = a.cfg.Clock
		}
		b.Widgets = append(b.Widgets, w)
		break
	}
	a.mu.Unlock()
	a.saveSettings()
	a.syncBars()
	a.invalidateBars()
	a.invalidate(a.settingsWindow())
}

// widgetInstance returns the widget with the given ID in the given bar,
// together with the bar it belongs to. Widget IDs only run within one bar,
// so the bar tells the instances apart.
func (a *App) widgetInstance(barID, widgetID string) (settings.Bar, settings.Widget, bool) {
	cfg := a.config()
	for _, bar := range cfg.Bars {
		if bar.ID != barID {
			continue
		}
		for _, w := range bar.Widgets {
			if w.ID == widgetID {
				return bar, w, true
			}
		}
	}
	return settings.Bar{}, settings.Widget{}, false
}

// updateWidget changes one widget instance and saves the configuration.
func (a *App) updateWidget(barID, widgetID string, mutate func(*settings.Widget)) {
	a.mu.Lock()
	found := false
	for i := range a.cfg.Bars {
		if a.cfg.Bars[i].ID != barID {
			continue
		}
		for j := range a.cfg.Bars[i].Widgets {
			w := &a.cfg.Bars[i].Widgets[j]
			if w.ID != widgetID {
				continue
			}
			mutate(w)
			found = true
			break
		}
	}
	a.mu.Unlock()
	if !found {
		return
	}
	a.saveSettings()
	a.syncBars()
	a.invalidateBars()
	a.invalidate(a.settingsWindow())
	a.invalidate(a.clockPopWindow())
	a.invalidate(a.controlPopWindow())
}

// selectedWidget returns the widget instance that the settings page shows.
func (a *App) selectedWidget() (settings.Bar, settings.Widget, bool) {
	barID, widgetID := a.selectedWidgetID()
	if barID == "" || widgetID == "" {
		return settings.Bar{}, settings.Widget{}, false
	}
	return a.widgetInstance(barID, widgetID)
}

// selectedWidgetID returns the IDs of the widget instance that the settings
// page shows.
func (a *App) selectedWidgetID() (string, string) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.widgetBar, a.widgetID
}

// setWidgetPopout moves the content of a widget out of the bar and into a
// window of its own.
func (a *App) setWidgetPopout(barID, widgetID string, popout bool) {
	a.updateWidget(barID, widgetID, func(w *settings.Widget) { w.Popout = popout })
	if !popout {
		a.hideClockPopFor(barID, widgetID)
	}
}

// hideClockPopFor closes the clock popup when it shows the given widget. An
// empty widget ID matches any widget of the bar.
func (a *App) hideClockPopFor(barID, widgetID string) {
	a.mu.RLock()
	match := a.clockPop.open && a.clockPop.bar == barID &&
		(widgetID == "" || a.clockPop.widget == widgetID)
	a.mu.RUnlock()
	if match {
		a.hideClockPop()
	}
}

// setWidgetClockUse24h switches one clock widget between the 12-hour and the
// 24-hour format.
func (a *App) setWidgetClockUse24h(barID, widgetID string, v bool) {
	a.updateWidget(barID, widgetID, func(w *settings.Widget) { w.Config.Clock.Use24h = v })
}

// setWidgetClockSeconds shows or hides the seconds of a clock widget.
func (a *App) setWidgetClockSeconds(barID, widgetID string, v bool) {
	a.updateWidget(barID, widgetID, func(w *settings.Widget) { w.Config.Clock.Seconds = v })
}

// setWidgetClockDate shows or hides the date of a clock widget.
func (a *App) setWidgetClockDate(barID, widgetID string, v bool) {
	a.updateWidget(barID, widgetID, func(w *settings.Widget) { w.Config.Clock.Date = v })
}

func (a *App) removeWidget(barID, widgetID string) {
	a.mu.Lock()
	for i := range a.cfg.Bars {
		b := &a.cfg.Bars[i]
		if b.ID != barID {
			continue
		}
		next := make([]settings.Widget, 0, len(b.Widgets))
		for _, w := range b.Widgets {
			if w.ID != widgetID {
				next = append(next, w)
			}
		}
		b.Widgets = next
		break
	}
	a.mu.Unlock()
	a.saveSettings()
	a.syncBars()
	a.invalidateBars()
	a.invalidate(a.settingsWindow())
	a.hideClockPopFor(barID, widgetID)
	a.hideControlPopFor(barID, widgetID)
}

// swapWidgets exchanges two widgets of the same bar and section. The drop
// target decides where the dragged widget lands; drops across sections are
// ignored so a widget never jumps to a different part of the bar.
func (a *App) swapWidgets(barID, fromID, toID string) {
	if fromID == toID {
		return
	}
	a.mu.Lock()
	changed := false
	for i := range a.cfg.Bars {
		b := &a.cfg.Bars[i]
		if b.ID != barID {
			continue
		}
		from, to := -1, -1
		for j, w := range b.Widgets {
			switch w.ID {
			case fromID:
				from = j
			case toID:
				to = j
			}
		}
		if from >= 0 && to >= 0 && b.Widgets[from].Section == b.Widgets[to].Section {
			b.Widgets[from], b.Widgets[to] = b.Widgets[to], b.Widgets[from]
			changed = true
		}
		break
	}
	a.mu.Unlock()
	if !changed {
		return
	}
	a.saveSettings()
	a.syncBars()
	a.invalidateBars()
	a.invalidate(a.settingsWindow())
}

// saveSettings persists the current in-memory configuration. It is used by
// the bar actions, which mutate a slice or a nested value directly.
func (a *App) saveSettings() {
	a.mu.Lock()
	a.cfg = a.cfg.Normalize()
	cfg := a.cfg
	a.cfgDirty = false
	a.mu.Unlock()
	if err := cfg.Save(); err != nil {
		logx.Warnf("lintel: %v", err)
	}
}

// flushSettings writes the configuration when a change is pending. The tick
// calls it, so a dragged slider writes the file once and not once per frame.
func (a *App) flushSettings() {
	a.mu.RLock()
	dirty := a.cfgDirty
	a.mu.RUnlock()
	if dirty {
		a.saveSettings()
	}
}
