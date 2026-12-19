package studio

import (
	"image2ai/internal/domain"
	"testing"
)

func TestPreviewUpscaleActions(t *testing.T) {
	a, tt, b, _ := fixture(t, 1280, 900)
	record := domain.ImageRecord{ID: "saved", Prompt: "山间小屋", MIMEType: "image/png", Width: 48, Height: 32, ProviderName: "本机模拟服务", Model: "studio-image"}
	a.openArtwork(record)
	settle(a, tt)
	if !tt.HasText("超分预计耗时：") {
		t.Fatal("the estimated upscale time must be shown")
	}
	click(t, tt, "超分 ×2")
	settle(a, tt)
	if b.upscaleID != "saved" || b.upscaleMode != "2x" || a.upscaleBusy {
		t.Fatalf("upscale action wrong: %q %q busy=%v", b.upscaleID, b.upscaleMode, a.upscaleBusy)
	}
	if !tt.HasText("超分完成：96×64。") {
		t.Fatal("the upscale result must be announced")
	}
	if a.previewRecord == nil || a.previewRecord.ID != "saved" || a.previewRecord.Width != 96 || a.previewRecord.Height != 64 || !tt.HasText("96 × 64 px") {
		t.Fatalf("the preview must switch to the upscaled image and dimensions: %+v", a.previewRecord)
	}
	click(t, tt, "超分 4K")
	settle(a, tt)
	if b.upscaleMode != "4k" {
		t.Fatalf("4K action wrong: %q", b.upscaleMode)
	}
	a.previewOpen = false
	tt.Frame()
	a.openArtwork(domain.ImageRecord{ID: "animated", Prompt: "动图", MIMEType: "image/gif", Width: 8, Height: 8})
	settle(a, tt)
	if _, ok := tt.Find("超分 ×2"); ok {
		t.Fatal("GIF works must not offer upscale")
	}
}

func TestComposerAutoUpscaleDefaultsOnAndSaves(t *testing.T) {
	a, tt, b, _ := fixture(t, 1280, 900)
	if a.autoUpscale == "off" {
		t.Fatal("auto upscale must be on by default")
	}
	if _, ok := tt.Find("自动超分"); !ok {
		t.Fatal("the composer must offer auto upscale")
	}
	click(t, tt, "自动超分")
	settle(a, tt)
	if a.autoUpscale != "off" || b.config.GenerationPreferences.AutoUpscale != "off" {
		t.Fatalf("turning auto upscale off must save: %q %q", a.autoUpscale, b.config.GenerationPreferences.AutoUpscale)
	}
	click(t, tt, "自动超分")
	settle(a, tt)
	if a.autoUpscale != "4k" || b.config.GenerationPreferences.AutoUpscale != "4k" {
		t.Fatalf("turning auto upscale on must save: %q %q", a.autoUpscale, b.config.GenerationPreferences.AutoUpscale)
	}
}
