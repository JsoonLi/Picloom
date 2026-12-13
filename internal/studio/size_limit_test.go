package studio

import (
	"os"
	"testing"
)

func TestOfficialSizeLimitShrinksRequestAndShowsNotice(t *testing.T) {
	message := "尺寸超出官方上限，已自动从 3552×4736 收缩为 2480×3312"
	for _, size := range [][2]int{{1280, 900}, {740, 560}, {375, 812}} {
		a, tt, _, _ := fixture(t, size[0], size[1])
		a.config.Providers[0].BaseURL = "https://api.openai.com/v1"
		a.ratio, a.resolution = "3:4", "4k"
		tt.Frame()
		if got := a.requestSize(); got != "2480x3312" {
			t.Fatalf("request size at %v = %q", size, got)
		}
		rect, ok := tt.Find(message)
		if !ok || rect.X < 0 || rect.X+rect.W > float32(size[0])+1 || rect.Y < 0 || rect.Y+rect.H > float32(size[1])+1 {
			t.Fatalf("the shrink notice is missing or clipped at %v: %+v", size, rect)
		}
		if output := os.Getenv("IMAGE2AI_SIZE_LIMIT_SNAPSHOTS"); output != "" {
			writeMarkupSnapshot(t, tt, output, "size-limit-"+fmtSize(size))
		}
	}
}

func TestCompatibleProviderKeepsSelectedSize(t *testing.T) {
	a, tt, _, _ := fixture(t, 1280, 900)
	a.ratio, a.resolution = "3:4", "4k"
	tt.Frame()
	if size := a.requestSize(); size != "3552x4736" {
		t.Fatalf("compatible request size = %q", size)
	}
	if tt.HasText("尺寸超出官方上限，已自动从 3552×4736 收缩为 2480×3312") {
		t.Fatal("compatible provider showed the official limit notice")
	}
}
