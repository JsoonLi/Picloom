//go:build darwin && amd64

package upscale

import _ "embed"

//go:embed assets/libonnxruntime-1.23.2-darwin-amd64.dylib.gz
var ortDylibGzip []byte

const platformSupported = true

func libraryName() string         { return "libonnxruntime.1.23.2.dylib" }
func libraryGzip() []byte         { return ortDylibGzip }
func extraFiles() []embeddedAsset { return nil }
