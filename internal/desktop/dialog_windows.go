package desktop

import (
	"runtime"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getOpenFileName = windows.NewLazySystemDLL("comdlg32.dll").NewProc("GetOpenFileNameW")

const (
	ofnNoChangeDir   = 0x00000008
	ofnPathMustExist = 0x00000800
	ofnFileMustExist = 0x00001000
	ofnExplorer      = 0x00080000
)

// openFileName is OPENFILENAMEW.
type openFileName struct {
	structSize    uint32
	owner         uintptr
	instance      uintptr
	filter        *uint16
	customFilter  *uint16
	maxCustom     uint32
	filterIndex   uint32
	file          *uint16
	maxFile       uint32
	fileTitle     *uint16
	maxFileTitle  uint32
	initialDir    *uint16
	title         *uint16
	flags         uint32
	fileOffset    uint16
	fileExtension uint16
	defExt        *uint16
	custData      uintptr
	hook          uintptr
	templateName  *uint16
	reserved      uintptr
	reserved2     uint32
	flagsEx       uint32
}

// fileFilters are the files the interface may ask for.
var fileFilters = map[string]string{
	"image": "PNG, JPEG, WebP\x00*.png;*.jpg;*.jpeg;*.webp\x00",
	"logo":  "PNG\x00*.png\x00",
	"audio": "AAC\x00*.aac\x00",
}

// pickFile shows the system's open dialog and returns the chosen path, or "".
// It runs on its own thread so the window keeps working underneath.
func pickFile(owner uintptr, kind string) string {
	filter, ok := fileFilters[kind]
	if !ok {
		return ""
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	filterText := utf16.Encode([]rune(filter + "\x00"))
	path := make([]uint16, 32768)
	o := openFileName{
		owner:   owner,
		filter:  &filterText[0],
		file:    &path[0],
		maxFile: uint32(len(path)),
		flags:   ofnExplorer | ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir,
	}
	o.structSize = uint32(unsafe.Sizeof(o))
	if chosen, _, _ := getOpenFileName.Call(uintptr(unsafe.Pointer(&o))); chosen == 0 {
		return ""
	}
	return windows.UTF16ToString(path)
}
