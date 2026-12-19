//go:build !((windows && amd64) || (darwin && (amd64 || arm64)))

package upscale

const platformSupported = false

func libraryName() string         { return "" }
func libraryGzip() []byte         { return nil }
func extraFiles() []embeddedAsset { return nil }
func prepareRuntime(string) error { return nil }
