//go:build darwin && arm64

package upscale

import _ "embed"

//go:embed assets/libonnxruntime-1.23.2-darwin-arm64.dylib.gz
var ortDylibGzip []byte

const platformSupported = true

func libraryName() string         { return "libonnxruntime.1.23.2.dylib" }
func libraryGzip() []byte         { return ortDylibGzip }
func extraFiles() []embeddedAsset { return nil }
