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

func TestUpscaleWorkUsesBuiltInModel(t *testing.T) {
	source := solidPNG(t, 24, 16)
	generateServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(source)}}})
	}))
	defer generateServer.Close()

	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	backend := New(store)
	if _, err := backend.SaveProxy(domain.ProxyConfig{Mode: "direct"}); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.SaveProviders([]domain.Provider{{ID: "local", Name: "本地", BaseURL: generateServer.URL, APIKey: "k", Models: []string{"m"}, Resolutions: []string{"2k"}, GenerationsPath: "/images/generations", EditsPath: "/images/edits"}}); err != nil {
		t.Fatal(err)
	}
	original, err := backend.Generate(context.Background(), domain.GenerateArgs{Prompt: "作品", ProviderID: "local", Model: "m", Size: "1024x1024"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := backend.UpscaleWork(context.Background(), original.ID, generation.UpscaleMode2x)
	if err != nil {
		t.Fatal(err)
	}
	if result.ID == original.ID || result.Width != 48 || result.Height != 32 || result.MIMEType != "image/png" || result.ProviderName != "本地 ×2" || result.ProviderID != "local" || result.Model != "m" {
		t.Fatalf("upscaled record wrong: %+v", result)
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
	if err != nil || len(page.Items) != 2 || page.Items[0].ID != result.ID {
		t.Fatalf("upscaled work must be the newest: %+v %v", page, err)
	}
	if _, err := backend.UpscaleWork(context.Background(), "missing", generation.UpscaleMode2x); err == nil {
		t.Fatal("a missing work must be refused")
	}
	if _, err := backend.UpscaleWork(context.Background(), original.ID, "other"); err == nil {
		t.Fatal("an unknown mode must be refused")
	}
}
