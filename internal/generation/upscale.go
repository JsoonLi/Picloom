package generation

import (
	"context"
	"fmt"
	"image2ai/internal/domain"
	"image2ai/internal/upscale"
	"os"
	"path/filepath"
	"time"
)

// Modes accepted by Upscale and UpscaleWork.
const (
	UpscaleMode2x = upscale.Mode2x
	UpscaleMode4K = upscale.Mode4K
)

// Upscale4KPixels is the pixel budget a 4K upscale fits into; it matches the
// 3840x2160 budget of the built-in Real-ESRGAN model wrapper.
const Upscale4KPixels = upscale.Budget4KPixels

// Upscale runs the built-in CPU super-resolution model over data.
func (s *Service) Upscale(ctx context.Context, data []byte, mode string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result, err := upscale.Infer(data, mode)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// SaveUpscaled stores upscaled image bytes as a new work derived from source.
// tag " ×2" or " 4K" is appended to the provider name to tell the results apart.
func (s *Service) SaveUpscaled(config domain.Config, source domain.ImageRecord, data []byte, tag string) (domain.ImageRecord, error) {
	mime, width, height, err := decodeImage(data)
	if err != nil {
		return domain.ImageRecord{}, err
	}
	id := newID()
	base, components := s.store.Root(), []string{"image-gen"}
	if config.ImageDirectory != "" {
		base, components = config.ImageDirectory, nil
	}
	directory, err := safeDirectory(base, append(components, "images")...)
	if err != nil {
		return domain.ImageRecord{}, err
	}
	imagePath := filepath.Join(directory, id+"."+imageExtension(mime))
	if err = writeImage(imagePath, data); err != nil {
		return domain.ImageRecord{}, err
	}
	record := domain.ImageRecord{
		ID: id, Prompt: source.Prompt, ProviderID: source.ProviderID, ProviderName: source.ProviderName + tag,
		Model: source.Model, Size: fmt.Sprintf("%dx%d", width, height), CreatedAt: time.Now().UnixMilli(),
		ImagePath: imagePath, MIMEType: mime, Width: width, Height: height, ReferenceCount: 0, ReferencePaths: []string{},
	}
	if err = s.store.ChangeHistory(func(rows *[]domain.ImageRecord) error {
		*rows = append([]domain.ImageRecord{record}, (*rows)...)
		return nil
	}); err != nil {
		_ = os.Remove(imagePath)
		return domain.ImageRecord{}, err
	}
	return record, nil
}

// UpscaleTag names an upscale result in the provider label.
func UpscaleTag(mode string) string {
	if mode == upscale.Mode4K {
		return " 4K"
	}
	return " ×2"
}
