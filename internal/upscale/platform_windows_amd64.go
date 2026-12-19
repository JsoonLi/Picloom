//go:build windows && amd64

package upscale

import (
	_ "embed"
	"path/filepath"
	"syscall"
	"unsafe"
)

//go:embed assets/onnxruntime-windows-amd64.dll.gz
var ortLibraryGzip []byte

//go:embed assets/onnxruntime_providers_shared-windows-amd64.dll.gz
var providersSharedGzip []byte

//go:embed assets/msvcp140.dll.gz
var msvcp140Gzip []byte

//go:embed assets/msvcp140_1.dll.gz
var msvcp140_1Gzip []byte

//go:embed assets/vcruntime140.dll.gz
var vcruntime140Gzip []byte

//go:embed assets/vcruntime140_1.dll.gz
var vcruntime140_1Gzip []byte

const platformSupported = true

func libraryName() string { return "onnxruntime.dll" }
func libraryGzip() []byte { return ortLibraryGzip }
func extraFiles() []embeddedAsset {
	return []embeddedAsset{
		{"onnxruntime_providers_shared.dll", providersSharedGzip},
		{"msvcp140.dll", msvcp140Gzip},
		{"msvcp140_1.dll", msvcp140_1Gzip},
		{"vcruntime140.dll", vcruntime140Gzip},
		{"vcruntime140_1.dll", vcruntime140_1Gzip},
	}
}

// prepareRuntime loads the bundled C++ runtime first and adds the extraction
// folder to the DLL search path, so onnxruntime.dll's imports resolve there
// even when the computer has no Visual C++ redistributable installed.
func prepareRuntime(dir string) error {
	for _, name := range []string{"vcruntime140.dll", "vcruntime140_1.dll", "msvcp140.dll", "msvcp140_1.dll", "onnxruntime_providers_shared.dll"} {
		if _, err := syscall.LoadLibrary(filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	kernel := syscall.NewLazyDLL("kernel32.dll")
	dirPtr, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	setDefault := kernel.NewProc("SetDefaultDllDirectories")
	addDir := kernel.NewProc("AddDllDirectory")
	// LOAD_LIBRARY_SEARCH_DEFAULT_DIRS | LOAD_LIBRARY_SEARCH_USER_DIRS
	if ok, _, _ := setDefault.Call(0x1000 | 0x0400); ok != 0 {
		addDir.Call(uintptr(unsafe.Pointer(dirPtr)))
	}
	return nil
}
