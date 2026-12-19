package application

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"image2ai/internal/domain"
	"image2ai/internal/generation"
	"image2ai/internal/storage"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func solidPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(40 + x*5), G: uint8(60 + y*7), B: 160, A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func newTestBackend(t *testing.T, source []byte) (*Backend, *storage.Store) {
	t.Helper()
	generateServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(source)}}})
	}))
	t.Cleanup(generateServer.Close)
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	backend := New(store)
	if _, err := backend.SaveProxy(domain.ProxyConfig{Mode: "direct"}); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.SaveProviders([]domain.Provider{{ID: "local", Name: "本地", BaseURL: generateServer.URL, APIKey: "k", Models: []string{"m"}, Resolutions: []string{"2k"}, GenerationsPath: "/images/generations", EditsPath: "/images/edits"}}); err != nil {
		t.Fatal(err)
	}
	return backend, store
}

func setAutoUpscale(t *testing.T, store *storage.Store, mode string) {
	t.Helper()
	if _, err := store.UpdateConfig(func(c *domain.Config) error {
		c.GenerationPreferences.AutoUpscale = mode
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestUpscaleWorkReplacesImageInPlace(t *testing.T) {
	source := solidPNG(t, 24, 16)
	backend, store := newTestBackend(t, source)
	setAutoUpscale(t, store, "off")
	original, err := backend.Generate(context.Background(), domain.GenerateArgs{Prompt: "作品", ProviderID: "local", Model: "m", Size: "1024x1024"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var progress []domain.UpscaleProgress
	result, err := backend.UpscaleWork(context.Background(), original.ID, generation.UpscaleMode2x, func(p domain.UpscaleProgress) {
		progress = append(progress, p)
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.ID != original.ID || result.Width != 48 || result.Height != 32 || result.MIMEType != "image/png" || result.ProviderName != "本地" || result.ProviderID != "local" || result.Model != "m" || result.Size != "48x32" {
		t.Fatalf("upscaled record wrong: %+v", result)
	}
	if len(progress) == 0 || progress[len(progress)-1].Total == 0 || progress[len(progress)-1].Done != progress[len(progress)-1].Total {
		t.Fatalf("upscale progress must finish every tile: %+v", progress)
	}
	data, err := os.ReadFile(result.ImagePath)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil || decoded.Bounds().Dx() != 48 || decoded.Bounds().Dy() != 32 {
		t.Fatalf("stored upscaled image wrong: %v %v", decoded, err)
	}
	page, err := backend.ListHistory(domain.HistoryQuery{All: true})
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != original.ID || page.Items[0].Width != 48 || page.Items[0].Height != 32 {
		t.Fatalf("upscaling must update the existing work: %+v %v", page, err)
	}
	if _, err := backend.UpscaleWork(context.Background(), "missing", generation.UpscaleMode2x, nil); err == nil {
		t.Fatal("a missing work must be refused")
	}
	if _, err := backend.UpscaleWork(context.Background(), original.ID, "other", nil); err == nil {
		t.Fatal("an unknown mode must be refused")
	}
}

func TestAutoUpscaleOnlyAppliesBelow2K(t *testing.T) {
	for _, tc := range []struct {
		width, height int
		want          bool
	}{
		{1024, 1024, true},
		{1536, 1024, true},
		{1277, 1232, true},
		{2048, 2048, false},
		{2368, 1776, false},
		{3527, 2352, false},
		{4096, 4096, false},
	} {
		record := domain.ImageRecord{MIMEType: "image/png", Width: tc.width, Height: tc.height}
		if got := shouldAutoUpscale(record); got != tc.want {
			t.Fatalf("%dx%d auto upscale=%v, want %v", tc.width, tc.height, got, tc.want)
		}
	}
	if shouldAutoUpscale(domain.ImageRecord{MIMEType: "image/gif", Width: 512, Height: 512}) {
		t.Fatal("GIF works must never be auto-upscaled")
	}
	if upscalableWork(domain.ImageRecord{MIMEType: "image/png", Width: 0, Height: 0}) {
		t.Fatal("works without dimensions must not be auto-upscaled")
	}
}

func TestGenerateAutoUpscalesTo4KByDefault(t *testing.T) {
	backend, _ := newTestBackend(t, solidPNG(t, 24, 16))
	var stages []string
	record, err := backend.Generate(context.Background(), domain.GenerateArgs{JobID: "auto", Prompt: "作品", ProviderID: "local", Model: "m", Size: "1024x1024"}, func(p domain.Progress) {
		stages = append(stages, p.Stage)
	})
	if err != nil {
		t.Fatal(err)
	}
	if record.Width < 3000 || record.Height < 2000 || int64(record.Width)*int64(record.Height) < generation.Upscale4KPixels-10000 {
		t.Fatalf("auto upscale must bring the generated work to the 4K budget: %dx%d", record.Width, record.Height)
	}
	if record.ProviderName != "本地" {
		t.Fatalf("auto upscale must keep the provider name: %q", record.ProviderName)
	}
	page, err := backend.ListHistory(domain.HistoryQuery{All: true})
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != record.ID || page.Items[0].Width != record.Width {
		t.Fatalf("auto upscale must update the generated work in place: %+v %v", page, err)
	}
	found := false
	for _, stage := range stages {
		if strings.HasPrefix(stage, "正在超分 4K") {
			found = true
		}
	}
	if !found {
		t.Fatalf("production stages must include the auto upscale step: %v", stages)
	}
	if _, err := backend.SavePreferences(domain.GenerationPreferences{Ratio: "1:1", Resolution: "2k", AutoUpscale: "8k"}); err == nil {
		t.Fatal("an unknown auto-upscale mode must be refused")
	}
}
