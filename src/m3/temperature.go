// Temperature cache, ported from material-color-utilities (Apache-2.0) via
// material-colors 0.4.2. Only the fidelity and content variants need it.

package m3

import (
	"math"
	"sort"
)

type temperatureCache struct {
	input         HCT
	hueColors     []HCT
	byTemp        []HCT
	temps         map[uint32]float64
	inputRelative float64
	complementHCT *HCT
}

func newTemperatureCache(input HCT) *temperatureCache {
	t := &temperatureCache{input: input, inputRelative: -1}
	t.hueColors = make([]HCT, 361)
	for hue := 0; hue <= 360; hue++ {
		t.hueColors[hue] = hctFrom(float64(hue), input.Chroma, input.Tone)
	}
	t.byTemp = make([]HCT, 0, len(t.hueColors)+1)
	t.temps = make(map[uint32]float64, len(t.hueColors)+1)
	for _, c := range t.hueColors {
		t.temps[c.ARGB] = rawTemperature(c)
		t.byTemp = append(t.byTemp, c)
	}
	t.byTemp = append(t.byTemp, input)
	t.temps[input.ARGB] = rawTemperature(input)
	sort.SliceStable(t.byTemp, func(i, j int) bool {
		return t.temps[t.byTemp[i].ARGB] < t.temps[t.byTemp[j].ARGB]
	})
	return t
}

func rawTemperature(color HCT) float64 {
	lab := labFromARGB(color.ARGB)
	hue := sanitizeDegrees(math.Atan2(lab[2], lab[1]) * 180.0 / pi)
	chroma := math.Hypot(lab[1], lab[2])
	return 0.02*math.Pow(chroma, 1.07)*math.Cos(sanitizeDegrees(hue-50.0)*pi/180.0) - 0.5
}

func (t *temperatureCache) warmest() HCT { return t.byTemp[len(t.byTemp)-1] }
func (t *temperatureCache) coldest() HCT { return t.byTemp[0] }

func (t *temperatureCache) relativeTemperature(c HCT) float64 {
	coldest := t.temps[t.coldest().ARGB]
	warmest := t.temps[t.warmest().ARGB]
	r := warmest - coldest
	if r == 0 {
		return 0.5
	}
	return (t.temps[c.ARGB] - coldest) / r
}

func (t *temperatureCache) inputRelativeTemperature() float64 {
	if t.inputRelative >= 0 {
		return t.inputRelative
	}
	t.inputRelative = t.relativeTemperature(t.input)
	return t.inputRelative
}

func temperatureIsBetween(angle, a, b float64) bool {
	if a < b {
		return a <= angle && angle <= b
	}
	return a <= angle || angle <= b
}

// analogous returns colors with differing hues, equidistant in temperature.
func (t *temperatureCache) analogous(count, divisions int) []HCT {
	startHue := int(math.Round(t.input.Hue))
	startHct := t.hueColors[startHue]
	lastTemp := t.relativeTemperature(startHct)
	allColors := []HCT{startHct}

	absoluteTotal := 0.0
	for i := 0; i < 360; i++ {
		hue := int(sanitizeDegrees(float64(startHue + i)))
		hct := t.hueColors[hue]
		temp := t.relativeTemperature(hct)
		absoluteTotal += math.Abs(temp - lastTemp)
		lastTemp = temp
	}

	tempStep := absoluteTotal / float64(divisions)
	totalTemp := 0.0
	lastTemp = t.relativeTemperature(startHct)
	hueAddend := 1

	for len(allColors) < divisions {
		hue := int(sanitizeDegrees(float64(startHue + hueAddend)))
		hct := t.hueColors[hue]
		temp := t.relativeTemperature(hct)
		delta := math.Abs(temp - lastTemp)
		totalTemp += delta

		desired := float64(len(allColors)) * tempStep
		satisfied := totalTemp >= desired
		indexAddend := 1
		for satisfied && len(allColors) < divisions {
			allColors = append(allColors, hct)
			next := float64(len(allColors)+indexAddend) * tempStep
			satisfied = totalTemp >= next
			indexAddend++
		}

		lastTemp = temp
		hueAddend++
		if hueAddend > 360 {
			for len(allColors) < divisions {
				allColors = append(allColors, hct)
			}
			break
		}
	}

	answers := []HCT{t.input}
	increaseCount := (count - 1) / 2
	for i := 1; i <= increaseCount; i++ {
		idx := -i
		for idx < 0 {
			idx += len(allColors)
		}
		if idx >= len(allColors) {
			idx %= len(allColors)
		}
		answers = append([]HCT{allColors[idx]}, answers...)
	}
	decreaseCount := count - increaseCount - 1
	for i := 1; i <= decreaseCount; i++ {
		idx := i
		for idx < 0 {
			idx += len(allColors)
		}
		if idx >= len(allColors) {
			idx %= len(allColors)
		}
		answers = append(answers, allColors[idx])
	}
	return answers
}

// complement returns the color across the color wheel.
func (t *temperatureCache) complement() HCT {
	if t.complementHCT != nil {
		return *t.complementHCT
	}

	coldestHct := t.coldest()
	warmestHct := t.warmest()
	coldestTemp := t.temps[coldestHct.ARGB]
	warmestTemp := t.temps[warmestHct.ARGB]

	coldestHue := coldestHct.Hue
	warmestHue := warmestHct.Hue
	rangeTemp := warmestTemp - coldestTemp
	startHueIsColdestToWarmest := temperatureIsBetween(t.input.Hue, coldestHue, warmestHue)

	startHue := coldestHue
	endHue := warmestHue
	if startHueIsColdestToWarmest {
		startHue = warmestHue
		endHue = coldestHue
	}

	smallestError := 1000.0
	answer := t.hueColors[int(math.Round(t.input.Hue))]
	complementRelative := 1.0 - t.inputRelativeTemperature()

	for hueAddend := 0; hueAddend <= 360; hueAddend++ {
		hue := sanitizeDegrees(startHue + float64(hueAddend))
		if !temperatureIsBetween(hue, startHue, endHue) {
			continue
		}
		possible := t.hueColors[int(math.Round(hue))]
		relative := (t.temps[possible.ARGB] - coldestTemp) / rangeTemp
		err := math.Abs(complementRelative - relative)
		if err < smallestError {
			smallestError = err
			answer = possible
		}
	}

	t.complementHCT = &answer
	return answer
}

func isDisliked(h HCT) bool {
	hue := int(math.Round(h.Hue))
	chroma := int(math.Round(h.Chroma))
	tone := int(math.Round(h.Tone))
	return hue >= 90 && hue <= 111 && chroma > 16 && tone < 65
}

func fixIfDisliked(h HCT) HCT {
	if isDisliked(h) {
		return hctFrom(h.Hue, h.Chroma, 70)
	}
	return h
}
