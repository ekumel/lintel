package m3

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func BenchmarkNewScheme(b *testing.B) {
	seed := ui.Hex("#f662a6")
	for i := 0; i < b.N; i++ {
		_ = NewSchemeVariant(seed, true, VariantFidelity)
	}
}
