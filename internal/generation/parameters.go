package generation

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

var Ratios = []string{"1:1", "2:3", "3:2", "3:4", "4:3", "4:5", "5:4", "9:16", "16:9", "21:9"}

const (
	// OfficialOpenAIMaxImageEdge and OfficialOpenAIMaxImagePixels are the
	// published limits for arbitrary GPT Image sizes.
	OfficialOpenAIMaxImageEdge   = 3840
	OfficialOpenAIMaxImagePixels = 8294400
)

// FitImageSize shrinks an over-limit WIDTHxHEIGHT request while keeping its
// aspect ratio as close as the 16-pixel grid allows. Sizes already within
// the limits are returned unchanged.
func FitImageSize(size string, maxEdge, maxPixels int) (string, bool) {
	var width, height int
	if _, err := fmt.Sscanf(size, "%dx%d", &width, &height); err != nil || fmt.Sprintf("%dx%d", width, height) != size || width <= 0 || height <= 0 {
		return size, false
	}
	overEdge := func(w, h int) bool { return maxEdge > 0 && (w > maxEdge || h > maxEdge) }
	overPixels := func(w, h int) bool { return maxPixels > 0 && w*h > maxPixels }
	if !overEdge(width, height) && !overPixels(width, height) {
		return size, false
	}
	scale := 1.0
	if edge := max(width, height); maxEdge > 0 && edge > maxEdge {
		scale = math.Min(scale, float64(maxEdge)/float64(edge))
	}
	if maxPixels > 0 && width*height > maxPixels {
		scale = math.Min(scale, math.Sqrt(float64(maxPixels)/float64(width*height)))
	}
	centerW := max(256, int(math.Floor(float64(width)*scale/16+1e-9))*16)
	centerH := max(256, int(math.Floor(float64(height)*scale/16+1e-9))*16)
	bestW, bestH := 0, 0
	bestRatio, bestPixels := math.Inf(1), 0
	ratio := float64(width) / float64(height)
	for dw := -2; dw <= 2; dw++ {
		for dh := -2; dh <= 2; dh++ {
			w, h := centerW+dw*16, centerH+dh*16
			if w < 256 || h < 256 || overEdge(w, h) || overPixels(w, h) {
				continue
			}
			ratioError := math.Abs(math.Log((float64(w) / float64(h)) / ratio))
			pixels := w * h
			if ratioError < bestRatio-1e-12 || (math.Abs(ratioError-bestRatio) <= 1e-12 && pixels > bestPixels) {
				bestW, bestH, bestRatio, bestPixels = w, h, ratioError, pixels
			}
		}
	}
	if bestW == 0 {
		return size, false
	}
	return fmt.Sprintf("%dx%d", bestW, bestH), true
}

func ComputeSize(ratio, resolution string) string {
	parts := strings.Split(ratio, ":")
	if len(parts) != 2 {
		return "1024x1024"
	}
	w, e1 := strconv.ParseFloat(parts[0], 64)
	h, e2 := strconv.ParseFloat(parts[1], 64)
	target := map[string]float64{"1k": 1024 * 1024, "2k": 2048 * 2048, "4k": 4096 * 4096}[resolution]
	if e1 != nil || e2 != nil || w <= 0 || h <= 0 || target == 0 || math.IsInf(w, 0) || math.IsInf(h, 0) || math.IsNaN(w) || math.IsNaN(h) {
		return "1024x1024"
	}
	round := func(v float64) int { return int(math.Max(256, math.Floor(v/16+0.5)*16)) }
	long := round(math.Sqrt(target * math.Max(w, h) / math.Min(w, h)))
	short := round(float64(long) * math.Min(w, h) / math.Max(w, h))
	if w >= h {
		return fmt.Sprintf("%dx%d", long, short)
	}
	return fmt.Sprintf("%dx%d", short, long)
}
func FindSizeCombo(size string) (string, string) {
	for _, r := range Ratios {
		for _, s := range []string{"2k", "4k"} {
			if ComputeSize(r, s) == size {
				return r, s
			}
		}
	}
	for _, r := range Ratios {
		if ComputeSize(r, "1k") == size {
			return r, "2k"
		}
	}
	return "3:4", "2k"
}
