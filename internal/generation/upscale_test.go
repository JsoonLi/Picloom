package generation

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"image2ai/internal/domain"
	"image2ai/internal/upscale"
	"os"
	"testing"
)

func TestUpscaleRunsBuiltInModel(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 24, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 24; x++ {
			source.SetNRGBA(x, y, color.NRGBA{R: uint8(20 + x*8), G: uint8(30 + y*10), B: 140, A: 255})
		}
	}
	source.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 128})
	var input bytes.Buffer
	if err := png.Encode(&input, source); err != nil {
		t.Fatal(err)
	}
	service := New(&memoryStore{root: t.TempDir(), config: domain.Config{Proxy: domain.ProxyConfig{Mode: "direct"}}})
	out, err := service.Upscale(context.Background(), input.Bytes(), UpscaleMode2x)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if bounds := decoded.Bounds(); bounds.Dx() != 48 || bounds.Dy() != 32 {
		t.Fatalf("2x output must be 48x32: %v", bounds)
	}
	if _, _, _, alpha := decoded.At(0, 0).RGBA(); alpha == 0xffff {
		t.Fatal("transparent source pixels must keep soft alpha after upscaling")
	}
	if _, _, _, alpha := decoded.At(24, 16).RGBA(); alpha != 0xffff {
		t.Fatalf("opaque center must stay opaque: %d", alpha)
	}
	if _, err := service.Upscale(context.Background(), input.Bytes(), "bigger"); err == nil {
		t.Fatal("an unknown upscale mode must be refused")
	}
}

func TestUpscaleTargets(t *testing.T) {
	if w, h, err := upscale.TargetSize(1024, 1024, UpscaleMode2x); err != nil || w != 2048 || h != 2048 {
		t.Fatalf("2x target: %d %d %v", w, h, err)
	}
	if w, h, err := upscale.TargetSize(1024, 1024, UpscaleMode4K); err != nil || w != 2880 || h != 2880 {
		t.Fatalf("4K target must fit the 3840x2160 budget: %d %d %v", w, h, err)
	}
	if w, h, err := upscale.TargetSize(3000, 2000, UpscaleMode4K); err != nil || w*h > Upscale4KPixels+Upscale4KPixels/500 || w < h {
		t.Fatalf("4K target must stay in budget and orientation: %d %d %v", w, h, err)
	}
	if _, _, err := upscale.TargetSize(2880, 2880, UpscaleMode4K); err == nil {
		t.Fatal("an image already at the 4K budget must be refused")
	}
	if _, _, err := upscale.TargetSize(10, 10, "weird"); err == nil {
		t.Fatal("unknown modes must be refused")
	}
}

func TestSaveUpscaledStoresANewWork(t *testing.T) {
	store := &memoryStore{root: t.TempDir(), config: domain.Config{Proxy: domain.ProxyConfig{Mode: "direct"}}}
	service := New(store)
	source := domain.ImageRecord{ID: "source", Prompt: "红苹果", ProviderID: "local", ProviderName: "本地", Model: "fixture-image"}
	record, err := service.SaveUpscaled(store.config, source, fixturePNG(), UpscaleTag(UpscaleMode2x))
	if err != nil {
		t.Fatal(err)
	}
	if record.ID == source.ID || record.ProviderName != "本地 ×2" || record.ProviderID != "local" || record.Model != "fixture-image" || record.Prompt != "红苹果" || record.Width != 4 || record.Height != 3 {
		t.Fatalf("upscaled record wrong: %+v", record)
	}
	data, err := os.ReadFile(record.ImagePath)
	if err != nil || string(data) != string(fixturePNG()) {
		t.Fatalf("upscaled bytes not stored: %v", err)
	}
	rows, _ := store.ReadHistory()
	if len(rows) != 1 || rows[0].ID != record.ID {
		t.Fatalf("upscaled work not added to history: %+v", rows)
	}
	if UpscaleTag(UpscaleMode4K) != " 4K" {
		t.Fatalf("4K tag wrong: %q", UpscaleTag(UpscaleMode4K))
	}
}
