package generation

import (
	"fmt"
	"testing"
)

func TestFitImageSizeKeepsOfficialLimits(t *testing.T) {
	tests := []struct {
		size, want string
		changed    bool
	}{
		{"3552x4736", "2480x3312", true},
		{"4096x4096", "2880x2880", true},
		{"5456x3072", "3808x2144", true},
		{"6256x2688", "3840x1648", true},
		{"2368x1776", "2368x1776", false},
		{"2048x2048", "2048x2048", false},
		{"auto", "auto", false},
		{"invalid", "invalid", false},
	}
	for _, tc := range tests {
		got, changed := FitImageSize(tc.size, OfficialOpenAIMaxImageEdge, OfficialOpenAIMaxImagePixels)
		if got != tc.want || changed != tc.changed {
			t.Errorf("FitImageSize(%q) = %q, %v; want %q, %v", tc.size, got, changed, tc.want, tc.changed)
		}
		if !tc.changed {
			continue
		}
		var w, h int
		if _, err := fmt.Sscanf(got, "%dx%d", &w, &h); err != nil {
			t.Fatalf("fitted size is not WIDTHxHEIGHT: %q", got)
		}
		if w%16 != 0 || h%16 != 0 || w > OfficialOpenAIMaxImageEdge || h > OfficialOpenAIMaxImageEdge || w*h > OfficialOpenAIMaxImagePixels {
			t.Fatalf("fitted size breaks official limits: %q", got)
		}
	}
}
