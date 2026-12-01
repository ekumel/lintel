package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/settings"
)

// The colour dropdowns of the bar, the widget outline and the launcher all
// offer the same roles, so a colour picked in one place is understood in the
// others.
var (
	colorRoleLabels = []string{
		"自动", "无", "轮廓", "轮廓变体", "阴影", "主色", "次色", "第三色", "错误色",
	}
	colorRoleValues = []string{
		settings.ColorAuto, settings.ColorNone, settings.ColorOutline,
		settings.ColorOutlineVariant, settings.ColorShadow, settings.ColorPrimary,
		settings.ColorSecondary, settings.ColorTertiary, settings.ColorError,
	}
)

// colorRoleLabel names a colour role.
func colorRoleLabel(role string) string {
	for i, value := range colorRoleValues {
		if value == role {
			return colorRoleLabels[i]
		}
	}
	return colorRoleLabels[0]
}

// colorRoleValue turns a label back into its colour role.
func colorRoleValue(label string) string {
	for i, name := range colorRoleLabels {
		if name == label {
			return colorRoleValues[i]
		}
	}
	return settings.ColorAuto
}

// colorRoleColor resolves a colour role against the theme. The automatic role
// follows the outline variant of the theme; the "none" role is transparent.
func colorRoleColor(th *m3.Theme, role string) ui.Color {
	switch role {
	case settings.ColorNone:
		return ui.Transparent
	case settings.ColorOutline:
		return th.Scheme.Outline
	case settings.ColorOutlineVariant:
		return th.Scheme.OutlineVariant
	case settings.ColorShadow:
		return th.Scheme.Shadow
	case settings.ColorPrimary:
		return th.Scheme.Primary
	case settings.ColorSecondary:
		return th.Scheme.Secondary
	case settings.ColorTertiary:
		return th.Scheme.Tertiary
	case settings.ColorError:
		return th.Scheme.Error
	default:
		return th.Scheme.OutlineVariant
	}
}
