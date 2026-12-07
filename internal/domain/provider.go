package domain

import (
	"net/url"
	"strings"
)

// IsOfficialOpenAI identifies the official service by its origin, not its name.
func (p Provider) IsOfficialOpenAI() bool {
	u, err := url.Parse(strings.TrimSpace(p.BaseURL))
	return err == nil && strings.EqualFold(u.Scheme, "https") &&
		strings.EqualFold(u.Hostname(), "api.openai.com") &&
		(u.Port() == "" || u.Port() == "443") && u.User == nil
}

func ValidImageQuality(quality string) bool {
	switch quality {
	case "low", "medium", "high", "auto":
		return true
	}
	return false
}

// GenerationQuality keeps legacy official configurations on the low-cost default.
// Other providers retain their existing request contract without a quality field.
func (p Provider) GenerationQuality() string {
	if !p.IsOfficialOpenAI() {
		return ""
	}
	if p.Quality == "" {
		return "low"
	}
	return p.Quality
}
