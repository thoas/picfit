package backend

// #cgo pkg-config: vips
// #include <stdlib.h>
// #include <vips/vips.h>
import "C"

import (
	"fmt"
	"slices"
	"sort"
	"sync"
	"unsafe"
)

// vipsUntrustedFormats are the formats libvips does not consider safe for untrusted input,
// their operations are blocked with VIPS_BLOCK_UNTRUSTED, picfit can enable them one by one.
var vipsUntrustedFormats = map[string][]string{
	"jxl": {"VipsForeignLoadJxl", "VipsForeignSaveJxl"},
	"svg": {"VipsForeignLoadSvg"},
}

// VipsUntrustedFormats returns the names accepted by AllowVipsFormats.
func VipsUntrustedFormats() []string {
	names := make([]string, 0, len(vipsUntrustedFormats))
	for name := range vipsUntrustedFormats {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// AllowVipsFormats enables the formats blocked by VIPS_BLOCK_UNTRUSTED, e.g. "svg" or "jxl".
func AllowVipsFormats(names []string) error {
	return setVipsFormatsBlocked(names, false)
}

// vipsAllowedFormats are the untrusted formats enabled by AllowVipsFormats.
var vipsAllowedFormats sync.Map

func vipsFormatAllowed(name string) bool {
	_, ok := vipsAllowedFormats.Load(name)
	return ok
}

// BlockVipsFormats blocks again formats enabled by AllowVipsFormats.
func BlockVipsFormats(names []string) error {
	return setVipsFormatsBlocked(names, true)
}

func setVipsFormatsBlocked(names []string, blocked bool) error {
	if err := ValidVipsFormats(names); err != nil {
		return err
	}
	startVips(0, nil)
	blockVipsOperations(names, blocked)
	return nil
}

// blockVipsOperations does not depend on the libvips version flagging these formats untrusted,
// startVips blocks all of them.
func blockVipsOperations(names []string, blocked bool) {
	for _, name := range names {
		if blocked {
			vipsAllowedFormats.Delete(name)
		} else {
			vipsAllowedFormats.Store(name, true)
		}
		for _, operation := range vipsUntrustedFormats[name] {
			cname := C.CString(operation)
			C.vips_operation_block_set(cname, C.gboolean(boolToGboolean(blocked)))
			C.free(unsafe.Pointer(cname))
		}
	}
}

func boolToGboolean(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ValidVipsFormats reports whether every name is accepted by AllowVipsFormats.
func ValidVipsFormats(names []string) error {
	for _, name := range names {
		if !slices.Contains(VipsUntrustedFormats(), name) {
			return fmt.Errorf("unknown vips format %q, available formats are %v", name, VipsUntrustedFormats())
		}
	}
	return nil
}
