//go:build windows

package pathx

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Cloud placeholder reparse tags: OneDrive plus the whole IO_REPARSE_TAG_CLOUD_n
// family. They are skipped like every other reparse point (invariant #2); the
// scanner only counts them so agent_notes can say coverage was affected.
const iO_REPARSE_TAG_ONEDRIVE = 0x80000021

// IsCloudReparseTag reports whether tag belongs to a cloud sync provider.
func IsCloudReparseTag(tag uint32) bool {
	return tag == iO_REPARSE_TAG_ONEDRIVE || tag&0xFFFF0FFF == 0x9000001A
}

type fileAttributeTagInfo struct {
	FileAttributes uint32
	ReparseTag     uint32
}

// CloudPlaceholder reports whether path is a cloud placeholder. It opens the
// entry WITHOUT following the reparse point and asks for its tag; failure is
// reported as false (rareness, not importance).
func CloudPlaceholder(path string) bool {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	h, err := windows.CreateFile(
		p,
		windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)

	var info fileAttributeTagInfo
	if err := windows.GetFileInformationByHandleEx(
		h,
		windows.FileAttributeTagInfo,
		(*byte)(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		return false
	}
	return IsCloudReparseTag(info.ReparseTag)
}
