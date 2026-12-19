package generation

import (
	"context"
	"errors"
	"fmt"
	"image2ai/internal/domain"
	"image2ai/internal/locale"
	"image2ai/internal/upscale"
	"math"
	"os"
	"path/filepath"
)

// Modes accepted by Upscale and UpscaleWork.
const (
	UpscaleMode2x = upscale.Mode2x
	UpscaleMode4K = upscale.Mode4K
)

// Upscale4KPixels is the pixel budget a 4K upscale fits into; it matches the
// 3840x2160 budget of the built-in Real-ESRGAN model wrapper.
const Upscale4KPixels = upscale.Budget4KPixels

// AutoUpscaleBelowPixels is the largest generated image that auto-upscale
// enlarges: results below the 2K pixel budget (2048x2048). Images already at
// 2K or 4K are left alone.
const AutoUpscaleBelowPixels = 2048 * 2048

// EstimateUpscaleSeconds gives a rough duration for an upscale on this CPU,
// used for the interface's estimated time.
func EstimateUpscaleSeconds(width, height int, mode string) int {
	if width <= 0 || height <= 0 {
		return 0
	}
	pixels := int64(width) * int64(height)
	seconds := float64(pixels)/1e6*29 + 2
	if mode == UpscaleMode4K {
		seconds += 3
	}
	return max(1, int(math.Ceil(seconds)))
}

// Upscale runs the built-in CPU super-resolution model over data, calling
// onProgress after each processed tile.
func (s *Service) Upscale(ctx context.Context, data []byte, mode string, onProgress func(done, total int)) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result, err := upscale.Infer(data, mode, onProgress)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// ReplaceWithUpscaled replaces the source work's image with upscaled bytes
// and updates its dimensions in place, keeping its ID, prompt and references.
func (s *Service) ReplaceWithUpscaled(source domain.ImageRecord, data []byte) (domain.ImageRecord, error) {
	mime, width, height, err := decodeImage(data)
	if err != nil {
		return domain.ImageRecord{}, err
	}
	if source.ImagePath == "" {
		return domain.ImageRecord{}, errors.New(locale.T("历史记录不存在。"))
	}
	directory := filepath.Dir(source.ImagePath)
	extension := imageExtension(mime)
	finalPath := filepath.Join(directory, source.ID+"."+extension)
	temp, err := os.CreateTemp(directory, ".upscale-*."+extension)
	if err != nil {
		return domain.ImageRecord{}, errors.New(locale.T("无法保存图片。"))
	}
	tempName := temp.Name()
	if _, err = temp.Write(data); err == nil {
		err = temp.Close()
	} else {
		temp.Close()
	}
	if err == nil {
		err = os.Chmod(tempName, 0600)
	}
	if err != nil {
		_ = os.Remove(tempName)
		return domain.ImageRecord{}, errors.New(locale.T("无法保存完整图片。"))
	}
	backup := ""
	samePath := finalPath == source.ImagePath
	if samePath {
		backup = finalPath + ".old-" + newID()
		if err = os.Rename(finalPath, backup); err != nil {
			_ = os.Remove(tempName)
			return domain.ImageRecord{}, errors.New(locale.T("无法保存图片。"))
		}
	} else if err = os.Rename(tempName, finalPath); err != nil {
		_ = os.Remove(tempName)
		return domain.ImageRecord{}, errors.New(locale.T("无法保存图片。"))
	}
	if samePath {
		if err = os.Rename(tempName, finalPath); err != nil {
			_ = os.Rename(backup, finalPath)
			_ = os.Remove(tempName)
			return domain.ImageRecord{}, errors.New(locale.T("无法保存图片。"))
		}
	}
	updated := source
	err = s.store.ChangeHistory(func(rows *[]domain.ImageRecord) error {
		for i := range *rows {
			if (*rows)[i].ID != source.ID {
				continue
			}
			row := &(*rows)[i]
			row.MIMEType, row.Width, row.Height = mime, width, height
			row.Size = fmt.Sprintf("%dx%d", width, height)
			row.ImagePath = finalPath
			updated = *row
			return nil
		}
		return errors.New(locale.T("历史记录不存在。"))
	})
	if err != nil {
		_ = os.Remove(finalPath)
		if samePath {
			_ = os.Rename(backup, finalPath)
		}
		return domain.ImageRecord{}, err
	}
	if samePath {
		_ = os.Remove(backup)
	} else {
		_ = os.Remove(source.ImagePath)
	}
	return updated, nil
}
