// Package upscale runs the built-in CPU super-resolution model (Real-ESRGAN
// general x4v3) with ONNX Runtime. The runtime library and model are embedded
// in the application, so no GPU or separate service is required.
package upscale

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"image2ai/internal/locale"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	ort "github.com/getcharzp/onnxruntime_purego"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	// Scale is the model's native upscale factor.
	Scale = 4
	// Tile is the largest input block sent to the model at once.
	Tile = 512
	// TilePad is the overlap kept around each tile to hide seams.
	TilePad = 32
	// MaxInputPixels is the largest source image (in pixels) accepted.
	MaxInputPixels = 6000000
	// Budget4KPixels is the 3840x2160 pixel budget of a 4K result.
	Budget4KPixels = 3840 * 2160
	// Mode2x doubles both image edges; Mode4K fits the image in a 4K budget.
	Mode2x = "2x"
	Mode4K = "4k"
	// OrtVersion names the ONNX Runtime shipped in the assets.
	OrtVersion = "1.23.2"
	modelName  = "realesr-general-x4v3.onnx"
)

//go:embed assets/realesr-general-x4v3.onnx.gz
var modelGzip []byte

// embeddedAsset is one compressed native file extracted to the cache.
type embeddedAsset struct {
	name string
	gz   []byte
}

var (
	engineMu   sync.Mutex
	inferMu    sync.Mutex
	engine     *ort.Engine
	session    *ort.Session
	inputName  string
	outputName string
)

// TargetSize returns the output dimensions for an image of width x height.
func TargetSize(width, height int, mode string) (int, int, error) {
	if width <= 0 || height <= 0 {
		return 0, 0, errors.New(locale.T("图片尺寸无效。"))
	}
	switch mode {
	case Mode2x:
		return width * 2, height * 2, nil
	case Mode4K:
		if int64(width)*int64(height) >= Budget4KPixels {
			return 0, 0, errors.New(locale.T("图片已达 4K，无需再超分。"))
		}
		scale := math.Sqrt(float64(Budget4KPixels) / float64(int64(width)*int64(height)))
		return max(1, int(math.Round(float64(width)*scale))), max(1, int(math.Round(float64(height)*scale))), nil
	default:
		return 0, 0, errors.New(locale.T("超分方式无效。"))
	}
}

// Infer returns a new PNG with the image enlarged by mode (Mode2x or Mode4K)
// using the built-in CPU model. onProgress, when set, is called with the
// number of processed tiles and the total tile count.
func Infer(data []byte, mode string, onProgress func(done, total int)) ([]byte, error) {
	if mode != Mode2x && mode != Mode4K {
		return nil, errors.New(locale.T("超分方式无效。"))
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New(locale.T("图片无法解码，请使用 PNG、JPEG、WebP、GIF 或 SVG。"))
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, errors.New(locale.T("图片尺寸无效。"))
	}
	if int64(width)*int64(height) > MaxInputPixels {
		return nil, errors.New(locale.T("图片过大，无法超分（最多 600 万像素）。"))
	}
	finalWidth, finalHeight, err := TargetSize(width, height, mode)
	if err != nil {
		return nil, err
	}
	if !platformSupported {
		return nil, errors.New(locale.T("当前系统不支持内置超分。"))
	}
	if err = ensureEngine(); err != nil {
		return nil, err
	}
	hasAlpha := false
	if opaque, ok := img.(interface{ Opaque() bool }); ok {
		hasAlpha = !opaque.Opaque()
	}
	src := image.NewNRGBA(image.Rect(0, 0, width, height))
	xdraw.Draw(src, src.Bounds(), img, bounds.Min, xdraw.Src)

	inferMu.Lock()
	big := image.NewNRGBA(image.Rect(0, 0, width*Scale, height*Scale))
	err = runTiles(src, big, onProgress)
	inferMu.Unlock()
	if err != nil {
		return nil, err
	}

	result := big
	if finalWidth != width*Scale || finalHeight != height*Scale {
		resized := image.NewNRGBA(image.Rect(0, 0, finalWidth, finalHeight))
		xdraw.CatmullRom.Scale(resized, resized.Bounds(), big, big.Bounds(), xdraw.Src, nil)
		result = resized
	}
	if hasAlpha {
		alpha := image.NewGray(image.Rect(0, 0, width, height))
		for i := 0; i < width*height; i++ {
			alpha.Pix[i] = src.Pix[i*4+3]
		}
		alphaOut := image.NewGray(image.Rect(0, 0, finalWidth, finalHeight))
		xdraw.CatmullRom.Scale(alphaOut, alphaOut.Bounds(), alpha, alpha.Bounds(), xdraw.Src, nil)
		for i := 0; i < finalWidth*finalHeight; i++ {
			result.Pix[i*4+3] = alphaOut.Pix[i]
		}
	}
	var out bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err = encoder.Encode(&out, result); err != nil {
		return nil, errors.New(locale.T("无法保存完整图片。"))
	}
	return out.Bytes(), nil
}

func cacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "Picloom", "Upscale", "ort-"+OrtVersion+"-"+runtime.GOOS+"-"+runtime.GOARCH)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return dir, nil
}

// ensureEngine extracts the embedded native library and model on first use
// and creates the ONNX Runtime session once per process.
func ensureEngine() error {
	engineMu.Lock()
	defer engineMu.Unlock()
	if session != nil {
		return nil
	}
	dir, err := cacheDir()
	if err != nil {
		return fmt.Errorf(locale.T("无法创建超分运行目录：%v"), err)
	}
	modelPath := filepath.Join(dir, modelName)
	if err = extractGzip(modelPath, modelGzip); err != nil {
		return fmt.Errorf(locale.T("无法解压内置超分模型：%v"), err)
	}
	libraryPath := filepath.Join(dir, libraryName())
	if err = extractGzip(libraryPath, libraryGzip()); err != nil {
		return fmt.Errorf(locale.T("无法解压内置超分引擎：%v"), err)
	}
	for _, asset := range extraFiles() {
		if err = extractGzip(filepath.Join(dir, asset.name), asset.gz); err != nil {
			return fmt.Errorf(locale.T("无法解压内置超分引擎：%v"), err)
		}
	}
	if err = prepareRuntime(dir); err != nil {
		return fmt.Errorf(locale.T("无法加载内置超分引擎：%v"), err)
	}
	loaded, err := ort.NewEngine(libraryPath)
	if err != nil {
		return fmt.Errorf(locale.T("无法加载内置超分引擎：%v"), err)
	}
	opened, err := loaded.NewSession(modelPath, nil)
	if err != nil {
		loaded.Destroy()
		return fmt.Errorf(locale.T("无法加载内置超分引擎：%v"), err)
	}
	if len(opened.InputNames) == 0 || len(opened.OutputNames) == 0 {
		opened.Destroy()
		loaded.Destroy()
		return errors.New(locale.T("内置超分模型格式无效。"))
	}
	engine, session = loaded, opened
	inputName, outputName = opened.InputNames[0], opened.OutputNames[0]
	return nil
}

func extractGzip(dest string, packed []byte) error {
	if info, err := os.Stat(dest); err == nil && info.Size() > 0 {
		return nil
	}
	reader, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return err
	}
	defer reader.Close()
	temp, err := os.CreateTemp(filepath.Dir(dest), filepath.Base(dest)+".*.tmp")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name)
	if _, err = io.Copy(temp, reader); err != nil {
		temp.Close()
		return err
	}
	if err = temp.Close(); err != nil {
		return err
	}
	_ = os.Chmod(name, 0700)
	return os.Rename(name, dest)
}

func runTiles(src, big *image.NRGBA, onProgress func(done, total int)) error {
	width, height := src.Bounds().Dx(), src.Bounds().Dy()
	tilesX := (width + Tile - 1) / Tile
	tilesY := (height + Tile - 1) / Tile
	total := tilesX * tilesY
	done := 0
	if onProgress != nil {
		onProgress(0, total)
	}
	for y0 := 0; y0 < height; y0 += Tile {
		tileHeight := min(Tile, height-y0)
		for x0 := 0; x0 < width; x0 += Tile {
			tileWidth := min(Tile, width-x0)
			sy0, sy1 := max(0, y0-TilePad), min(height, y0+tileHeight+TilePad)
			sx0, sx1 := max(0, x0-TilePad), min(width, x0+tileWidth+TilePad)
			pw, ph := sx1-sx0, sy1-sy0
			input := make([]float32, 3*pw*ph)
			for y := sy0; y < sy1; y++ {
				row := src.Pix[(y*width+sx0)*4 : (y*width+sx1)*4]
				base := (y - sy0) * pw
				for x := 0; x < pw; x++ {
					index := base + x
					input[index] = float32(row[x*4]) / 255
					input[pw*ph+index] = float32(row[x*4+1]) / 255
					input[2*pw*ph+index] = float32(row[x*4+2]) / 255
				}
			}
			tensor, err := ort.NewTensor([]int64{1, 3, int64(ph), int64(pw)}, input)
			if err != nil {
				return fmt.Errorf(locale.T("内置超分运行失败：%v"), err)
			}
			outputs, err := session.Run(map[string]*ort.Value{inputName: tensor})
			tensor.Destroy()
			if err != nil {
				return fmt.Errorf(locale.T("内置超分运行失败：%v"), err)
			}
			value := outputs[outputName]
			if value == nil {
				return errors.New(locale.T("内置超分输出无效。"))
			}
			values, err := ort.GetTensorData[float32](value)
			outW, outH := pw*Scale, ph*Scale
			if err == nil && len(values) != 3*outW*outH {
				err = errors.New("unexpected output shape")
			}
			if err != nil {
				value.Destroy()
				return fmt.Errorf(locale.T("内置超分运行失败：%v"), err)
			}
			offX, offY := (x0-sx0)*Scale, (y0-sy0)*Scale
			plane := outW * outH
			for ty := 0; ty < tileHeight*Scale; ty++ {
				srcRow := (offY + ty) * outW
				dstRow := (y0*Scale+ty)*big.Stride + x0*Scale*4
				for tx := 0; tx < tileWidth*Scale; tx++ {
					index := srcRow + offX + tx
					dst := dstRow + tx*4
					big.Pix[dst] = toByte(values[index])
					big.Pix[dst+1] = toByte(values[plane+index])
					big.Pix[dst+2] = toByte(values[2*plane+index])
					big.Pix[dst+3] = 255
				}
			}
			value.Destroy()
			done++
			if onProgress != nil {
				onProgress(done, total)
			}
		}
	}
	return nil
}

func toByte(value float32) uint8 {
	if value <= 0 {
		return 0
	}
	if value >= 1 {
		return 255
	}
	return uint8(value*255 + 0.5)
}
