package clipboard

import (
	"strings"
	"testing"
)

func TestChooseMIMEPrefersStructuredData(t *testing.T) {
	cases := []struct {
		name   string
		offers []string
		want   string
		ok     bool
	}{
		{"uri list wins", []string{"text/plain", "text/uri-list"}, "text/uri-list", true},
		{"png before text", []string{"text/plain;charset=utf-8", "image/png"}, "image/png", true},
		{"utf8 before plain", []string{"text/plain", "text/plain;charset=utf-8"}, "text/plain;charset=utf-8", true},
		{"case insensitive", []string{"IMAGE/PNG"}, "image/png", true},
		{"other text charset", []string{"text/plain;charset=iso-8859-1"}, "text/plain;charset=iso-8859-1", true},
		{"nothing", []string{"application/octet-stream"}, "", false},
	}
	for _, tc := range cases {
		got, ok := ChooseMIME(tc.offers)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: ChooseMIME(%v) = %q, %v; want %q, %v", tc.name, tc.offers, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSensitiveOfferIsSkipped(t *testing.T) {
	if !Sensitive([]string{"text/plain", "x-kde-passwordManagerHint"}) {
		t.Fatal("password manager hint was not detected")
	}
	if Sensitive([]string{"text/plain"}) {
		t.Fatal("plain text was marked sensitive")
	}
}

func TestStoreDeduplicatesAndEvicts(t *testing.T) {
	s := NewStore()
	s.SetLimits(2, 0)
	first, ok := s.Add(KindText, "text/plain", []byte("first"))
	if !ok {
		t.Fatal("first add failed")
	}
	if _, ok := s.Add(KindText, "text/plain", []byte("second")); !ok {
		t.Fatal("second add failed")
	}
	again, ok := s.Add(KindText, "text/plain", []byte("first"))
	if !ok {
		t.Fatal("duplicate add failed")
	}
	if again.ID != first.ID {
		t.Fatalf("duplicate got a new ID: %d != %d", again.ID, first.ID)
	}
	list := s.List()
	if len(list) != 2 || list[0].Preview != "first" || list[1].Preview != "second" {
		t.Fatalf("after duplicate list = %+v", list)
	}
	if _, ok := s.Add(KindText, "text/plain", []byte("third")); !ok {
		t.Fatal("third add failed")
	}
	list = s.List()
	if len(list) != 2 || list[0].Preview != "third" || list[1].Preview != "first" {
		t.Fatalf("after eviction list = %+v", list)
	}
}

func TestStoreBytesAndDelete(t *testing.T) {
	s := NewStore()
	e, _ := s.Add(KindText, "text/plain", []byte("hello"))
	if s.Bytes() != 5 {
		t.Fatalf("bytes = %d", s.Bytes())
	}
	if !s.Delete(e.ID) || s.Count() != 0 || s.Bytes() != 0 {
		t.Fatalf("delete left count=%d bytes=%d", s.Count(), s.Bytes())
	}
}

func TestPreviewCollapsesText(t *testing.T) {
	got := Preview(KindText, "text/plain", []byte("  hello\n\n world\t "))
	if got != "hello world" {
		t.Fatalf("preview = %q", got)
	}
	long := strings.Repeat("a", 300)
	if len([]rune(Preview(KindText, "text/plain", []byte(long)))) != 200 {
		t.Fatalf("preview was not capped")
	}
}

func TestOfferMIMEs(t *testing.T) {
	offers := OfferMIMEs("text/plain;charset=utf-8", KindText)
	for _, want := range []string{"text/plain;charset=utf-8", "UTF8_STRING", "TEXT"} {
		found := false
		for _, offer := range offers {
			if offer == want {
				found = true
			}
		}
		if !found {
			t.Errorf("text offers missing %q: %v", want, offers)
		}
	}
	img := OfferMIMEs("image/png", KindImage)
	if len(img) != 1 || img[0] != "image/png" {
		t.Fatalf("image offers = %v", img)
	}
}
