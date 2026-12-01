package studio

import (
	"testing"

	"image2ai/internal/domain"
)

func TestArtworkSizeLabelPrefersReturnedImageDimensions(t *testing.T) {
	record := domain.ImageRecord{
		MIMEType: "image/png",
		Size:     "1024x1024",
		Width:    1536,
		Height:   1024,
	}
	if got, want := artworkSizeLabel(record), "1536 × 1024 px"; got != want {
		t.Fatalf("artworkSizeLabel() = %q, want %q", got, want)
	}
}

func TestArtworkSizeLabelFallsBackToRequestedSize(t *testing.T) {
	record := domain.ImageRecord{MIMEType: "image/png", Size: "1024x1024"}
	if got, want := artworkSizeLabel(record), record.Size; got != want {
		t.Fatalf("artworkSizeLabel() = %q, want %q", got, want)
	}
}
