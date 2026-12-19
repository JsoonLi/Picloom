//go:build darwin && (amd64 || arm64)

package upscale

import (
	"os/exec"
	"path/filepath"
)

// prepareRuntime ad-hoc signs the extracted dylib so Apple silicon accepts
// the code signature and the unsigned download is not blocked by quarantine.
func prepareRuntime(dir string) error {
	lib := filepath.Join(dir, libraryName())
	_ = exec.Command("/usr/bin/xattr", "-c", lib).Run()
	_ = exec.Command("/usr/bin/codesign", "--force", "--sign", "-", lib).Run()
	return nil
}
