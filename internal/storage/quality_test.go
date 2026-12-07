package storage

import (
	"encoding/json"
	"image2ai/internal/domain"
	"os"
	"path/filepath"
	"testing"
)

func TestOfficialQualityLegacyDefaultAndPersistence(t *testing.T) {
	s := openTest(t)
	c, err := s.UpdateConfig(func(c *domain.Config) error {
		c.Providers[0].Quality = "" // A configuration saved before quality existed.
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	c, err = s.ReadConfig()
	if err != nil || c.Providers[0].Quality != "low" {
		t.Fatalf("legacy official quality = %q, error %v", c.Providers[0].Quality, err)
	}
	for _, quality := range []string{"low", "medium", "high", "auto"} {
		if _, err := s.UpdateConfig(func(c *domain.Config) error {
			c.Providers[0].Quality = quality
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(s.Root(), "config.json"))
		if err != nil {
			t.Fatal(err)
		}
		var persisted domain.Config
		if err := json.Unmarshal(raw, &persisted); err != nil {
			t.Fatal(err)
		}
		loaded, err := s.ReadConfig()
		if err != nil || persisted.Providers[0].Quality != quality || loaded.Providers[0].Quality != quality {
			t.Fatalf("quality %q did not survive save and reload: %v", quality, err)
		}
	}
}

func TestInvalidQualityDoesNotOverwriteConfiguration(t *testing.T) {
	s := openTest(t)
	if _, err := s.UpdateConfig(func(c *domain.Config) error { c.Theme = "dark"; return nil }); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Root(), "config.json")
	before, _ := os.ReadFile(path)
	if _, err := s.UpdateConfig(func(c *domain.Config) error { c.Providers[0].Quality = "ultra"; return nil }); err == nil {
		t.Fatal("invalid quality accepted")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("invalid quality overwrote the existing configuration")
	}
}
