// Package application composes the UI's narrow capabilities without a generic IPC bridge.
package application

import (
	"context"
	"errors"
	"fmt"
	"image2ai/internal/domain"
	"image2ai/internal/generation"
	"image2ai/internal/locale"
	"image2ai/internal/network"
	"image2ai/internal/storage"
	"os"
	"path/filepath"
	"slices"
	"time"
	"unicode/utf16"
)

type Backend struct {
	Store     *storage.Store
	Generator *generation.Service
}

var _ domain.Backend = (*Backend)(nil)

func New(store *storage.Store) *Backend {
	return &Backend{Store: store, Generator: generation.New(store)}
}
func (b *Backend) LoadConfig() (domain.Config, error) { return b.Store.ReadConfig() }
func (b *Backend) SaveProviders(values []domain.Provider) (domain.Config, error) {
	providers, err := generation.NormalizeProviders(values)
	if err != nil {
		return domain.Config{}, err
	}
	return b.Store.UpdateConfig(func(c *domain.Config) error { c.Providers = providers; return nil })
}
func (b *Backend) SaveProxy(proxy domain.ProxyConfig) (domain.Config, error) {
	if err := network.ValidateProxy(proxy); err != nil {
		return domain.Config{}, err
	}
	return b.Store.UpdateConfig(func(c *domain.Config) error { c.Proxy = proxy; return nil })
}

// UpscaleWork replaces work id's image with an upscaled copy (mode "2x" or
// "4k") and updates its dimensions in place.
func (b *Backend) UpscaleWork(ctx context.Context, id, mode string, progress func(domain.UpscaleProgress)) (domain.ImageRecord, error) {
	return b.upscaleRecord(ctx, id, mode, progress)
}

func (b *Backend) upscaleRecord(ctx context.Context, id, mode string, progress func(domain.UpscaleProgress)) (domain.ImageRecord, error) {
	page, err := b.Store.List(domain.HistoryQuery{All: true})
	if err != nil {
		return domain.ImageRecord{}, err
	}
	var source domain.ImageRecord
	found := false
	for _, item := range page.Items {
		if item.ID == id {
			source, found = item, true
			break
		}
	}
	if !found {
		return domain.ImageRecord{}, errors.New(locale.T("历史记录不存在。"))
	}
	switch source.MIMEType {
	case "image/png", "image/jpeg", "image/webp":
	default:
		return domain.ImageRecord{}, errors.New(locale.T("仅支持 PNG、JPEG 或 WebP 图片超分。"))
	}
	data, err := b.Store.ReadImage(id)
	if err != nil {
		return domain.ImageRecord{}, err
	}
	upscaled, err := b.Generator.Upscale(ctx, data, mode, func(done, total int) {
		if progress != nil {
			progress(domain.UpscaleProgress{Done: done, Total: total})
		}
	})
	if err != nil {
		return domain.ImageRecord{}, err
	}
	updated, err := b.Generator.ReplaceWithUpscaled(source, upscaled)
	if err != nil {
		return domain.ImageRecord{}, err
	}
	_ = b.Store.ForgetThumbnails(id)
	return updated, nil
}
func (b *Backend) SaveTheme(theme string) (domain.Config, error) {
	if theme != "system" && theme != "light" && theme != "dark" {
		return domain.Config{}, errors.New(locale.T("外观设置无效。"))
	}
	return b.Store.UpdateConfig(func(c *domain.Config) error { c.Theme = theme; return nil })
}
func (b *Backend) SaveColorTheme(id string) (domain.Config, error) {
	if !domain.ValidColorTheme(id) {
		return domain.Config{}, errors.New(locale.T("配色方案无效。"))
	}
	return b.Store.UpdateConfig(func(c *domain.Config) error { c.ColorTheme = id; return nil })
}

// SaveImageDirectory chooses where new works are saved; an empty directory
// returns to the data directory. Works saved before stay where they are.
func (b *Backend) SaveImageDirectory(directory string) (domain.Config, error) {
	if directory != "" {
		if !filepath.IsAbs(directory) {
			return domain.Config{}, errors.New(locale.T("请选择一个完整的文件夹路径。"))
		}
		directory = filepath.Clean(directory)
		canonical, err := filepath.EvalSymlinks(directory)
		if err != nil {
			return domain.Config{}, errors.New(locale.T("所选文件夹不存在或无法访问。"))
		}
		directory = canonical
		info, err := os.Stat(directory)
		if err != nil || !info.IsDir() {
			return domain.Config{}, errors.New(locale.T("所选文件夹不存在或无法访问。"))
		}
		probe, err := os.CreateTemp(directory, ".picloom-*.tmp")
		if err != nil {
			return domain.Config{}, errors.New(locale.T("所选文件夹不可写入，请换一个位置。"))
		}
		name := probe.Name()
		probe.Close()
		os.Remove(name)
		if same, _ := sameDirectory(directory, filepath.Join(b.Store.Root(), "image-gen")); same {
			directory = ""
		}
	}
	return b.Store.UpdateConfig(func(c *domain.Config) error {
		if c.ImageDirectory == directory {
			return nil
		}
		if c.ImageDirectory != "" && !slices.Contains(c.PreviousImageDirectories, c.ImageDirectory) {
			c.PreviousImageDirectories = append(c.PreviousImageDirectories, c.ImageDirectory)
		}
		c.ImageDirectory = directory
		return nil
	})
}

func sameDirectory(a, b string) (bool, error) {
	x, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	y, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	return os.SameFile(x, y), nil
}

// SaveLanguage keeps the interface language: "system" or a supported tag.
func (b *Backend) SaveLanguage(language string) (domain.Config, error) {
	if language != "system" && language != locale.Chinese && language != locale.English {
		return domain.Config{}, errors.New(locale.T("界面语言无效。"))
	}
	return b.Store.UpdateConfig(func(c *domain.Config) error { c.Language = language; return nil })
}

func (b *Backend) SavePreferences(p domain.GenerationPreferences) (domain.Config, error) {
	if err := generation.ValidateGIFSettings(p.GIFSize, p.GIFFrameCount, p.GIFFrameDurationMS); err != nil {
		return domain.Config{}, err
	}
	valid := false
	for _, r := range []string{"1:1", "2:3", "3:2", "3:4", "4:3", "4:5", "5:4", "9:16", "16:9", "21:9"} {
		if r == p.Ratio {
			valid = true
		}
	}
	if !valid || !generation.ValidOutputFormat(p.OutputFormat) || (p.Resolution != "2k" && p.Resolution != "4k") || len(utf16.Encode([]rune(p.ProviderID))) > 200 || len(utf16.Encode([]rune(p.Model))) > 200 {
		return domain.Config{}, errors.New(locale.T("生成偏好无效。"))
	}
	if p.AutoUpscale != "" && p.AutoUpscale != "4k" && p.AutoUpscale != "off" {
		return domain.Config{}, errors.New(locale.T("生成偏好无效。"))
	}
	return b.Store.UpdateConfig(func(c *domain.Config) error { c.GenerationPreferences = p; return nil })
}
func (b *Backend) DiscoverModels(ctx context.Context, p domain.Provider) ([]string, error) {
	return b.Generator.DiscoverModels(ctx, p)
}
func (b *Backend) DiscoverPricing(ctx context.Context, id string) ([]domain.ModelPricing, error) {
	return b.Generator.DiscoverPricing(ctx, id)
}
func (b *Backend) Generate(ctx context.Context, args domain.GenerateArgs, progress func(domain.Progress)) (domain.ImageRecord, error) {
	config, err := b.Store.ReadConfig()
	if err != nil {
		return domain.ImageRecord{}, err
	}
	auto := config.GenerationPreferences.AutoUpscale != "off"
	var heldCompleted *domain.Progress
	report := progress
	if auto && progress != nil {
		report = func(p domain.Progress) {
			if p.Status == "completed" || p.Progress >= 100 {
				copy := p
				heldCompleted = &copy
				return
			}
			progress(p)
		}
	}
	record, err := b.Generator.Generate(ctx, args, report)
	if err != nil {
		return record, err
	}
	if auto && shouldAutoUpscale(record) {
		started := time.Now()
		updated, upscaleErr := b.upscaleRecord(ctx, record.ID, generation.UpscaleMode4K, func(p domain.UpscaleProgress) {
			if progress == nil {
				return
			}
			stage := fmt.Sprintf(locale.T("正在超分 4K…（预计约 %d 秒）"), generation.EstimateUpscaleSeconds(record.Width, record.Height, generation.UpscaleMode4K))
			value := 80
			if p.Total > 0 && p.Done > 0 {
				percent := p.Done * 100 / p.Total
				value = 80 + percent*18/100
				if p.Done >= p.Total {
					stage = fmt.Sprintf(locale.T("正在超分 4K… %d%%（正在收尾）"), percent)
				} else {
					elapsed := time.Since(started)
					remaining := time.Duration(float64(elapsed) / float64(p.Done) * float64(p.Total-p.Done))
					stage = fmt.Sprintf(locale.T("正在超分 4K… %d%%（预计剩余 %d 秒）"), percent, max(1, int(remaining.Seconds()+0.999)))
				}
			}
			progress(domain.Progress{JobID: args.JobID, Progress: value, Stage: stage, Status: "generating"})
		})
		if upscaleErr == nil {
			record = updated
		}
	}
	if progress != nil {
		if heldCompleted != nil {
			progress(*heldCompleted)
		} else {
			progress(domain.Progress{JobID: args.JobID, Progress: 100, Stage: locale.T("已完成"), Status: "completed"})
		}
	}
	return record, nil
}

func upscalableWork(record domain.ImageRecord) bool {
	switch record.MIMEType {
	case "image/png", "image/jpeg", "image/webp":
		return record.Width > 0 && record.Height > 0
	}
	return false
}

// shouldAutoUpscale enlarges only images below the 2K pixel budget; a result
// that is already 2K or 4K is not upscaled again.
func shouldAutoUpscale(record domain.ImageRecord) bool {
	return upscalableWork(record) && int64(record.Width)*int64(record.Height) < generation.AutoUpscaleBelowPixels
}
func (b *Backend) ListHistory(q domain.HistoryQuery) (domain.HistoryPage, error) {
	return b.Store.List(q)
}
func (b *Backend) Favorite(id string, value bool) (domain.ImageRecord, error) {
	return b.Store.Favorite(id, value)
}
func (b *Backend) Delete(id string) error { return b.Store.Delete(id) }
func (b *Backend) ReadImage(id string) ([]byte, error) {
	return validatedImageRead(b.Store.ReadImage(id))
}
func (b *Backend) ReadThumbnail(id string, w, h int) ([]byte, error) {
	if w < 1 || h < 1 || w > generation.MaxThumbnailSide || h > generation.MaxThumbnailSide {
		return nil, errors.New(locale.T("缩略图尺寸无效。"))
	}
	if data, err := b.Store.ReadThumbnail(id, w, h); err == nil && generation.ValidateImageConfig(data) == nil {
		return data, nil
	}
	original, err := b.ReadImage(id)
	if err != nil {
		return nil, err
	}
	img, err := generation.Thumbnail(original, w, h)
	if err != nil {
		return nil, err
	}
	format, _ := generation.ImageFormat(original)
	if bounds, err := generation.ImageSize(original); err == nil && img.Bounds().Size() == bounds && format != "svg" && format != "gif" {
		return original, nil // already small: no copy, no re-encoding loss
	}
	data, err := generation.EncodeThumbnail(img)
	if err != nil {
		return nil, err
	}
	// The cache only saves later decodes; a failed write still shows the image.
	_ = b.Store.WriteThumbnail(id, w, h, data)
	return data, nil
}
func (b *Backend) ReadReference(id string, index int) ([]byte, error) {
	return validatedImageRead(b.Store.ReadReference(id, index))
}

// Legacy history may predate the generation validator. Bound every image at
// the shared read boundary before thumbnail, preview or clipboard decoding.
func validatedImageRead(data []byte, err error) ([]byte, error) {
	if err != nil {
		return nil, err
	}
	if err := generation.ValidateImageConfig(data); err != nil {
		return nil, err
	}
	return data, nil
}
