package domain

import (
	"net/url"
	"strings"
)

// APIKeys returns the provider's usable keys in their configured order. A
// provider saved before keys existed falls back to its single APIKey.
func (p Provider) APIKeys() []ProviderKey {
	if len(p.Keys) == 0 {
		if key := strings.TrimSpace(p.APIKey); key != "" {
			return []ProviderKey{{Key: key}}
		}
		return nil
	}
	keys := make([]ProviderKey, 0, len(p.Keys))
	for _, entry := range p.Keys {
		key := strings.TrimSpace(entry.Key)
		if key == "" {
			continue
		}
		keys = append(keys, ProviderKey{Name: strings.TrimSpace(entry.Name), Key: key})
	}
	return keys
}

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
