package app

import (
	"reflect"
	"testing"
)

func TestSplitFontFamilies(t *testing.T) {
	out := "Noto Sans CJK SC,Noto Sans CJK SC Thin\nHarmonyOS Sans SC,鸿蒙黑体\n\nDejaVu Sans\n"
	got := splitFontFamilies(out)
	want := []string{"DejaVu Sans", "HarmonyOS Sans SC", "Noto Sans CJK SC", "Noto Sans CJK SC Thin", "鸿蒙黑体"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("splitFontFamilies() = %v, want %v", got, want)
	}
}

func TestSplitFontFamiliesEmpty(t *testing.T) {
	if got := splitFontFamilies(""); len(got) != 0 {
		t.Errorf("empty output = %v, want none", got)
	}
}

func TestParseIconThemeName(t *testing.T) {
	data := []byte(`
# a comment
[Icon Theme]
Name=Papirus-Dark
Comment=...
`)
	if got, ok := parseIconThemeName(data); !ok || got != "Papirus-Dark" {
		t.Errorf("parseIconThemeName() = %q, %v", got, ok)
	}
}

func TestParseIconThemeNameIgnoresOtherSections(t *testing.T) {
	data := []byte("[Desktop Entry]\nName=Wrong\n[Icon Theme]\nComment=No name\n")
	if got, ok := parseIconThemeName(data); ok {
		t.Errorf("parseIconThemeName() = %q, want no name", got)
	}
}
