package folder

import (
	"path"
	"strings"
)

// FileType returns the stable type key for the slash-separated path name:
// "text", "image", "video", "audio", "document", "archive" or "other".
//
// IsText takes precedence; every other type is decided by the file extension
// alone, ignoring case.
func FileType(name string) string {
	if IsText(name) {
		return "text"
	}

	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg", ".jpe", ".jfif", ".png", ".apng", ".gif", ".bmp",
		".webp", ".tif", ".tiff", ".heic", ".heif", ".avif", ".jxl", ".jp2",
		".svg", ".svgz", ".ico", ".icns", ".tga", ".psd", ".ai", ".eps",
		".raw", ".dng", ".cr2", ".cr3", ".nef", ".arw", ".orf", ".rw2",
		".raf":
		return "image"

	case ".mp4", ".m4v", ".mov", ".qt", ".mkv", ".webm", ".avi", ".wmv",
		".asf", ".flv", ".f4v", ".mpg", ".mpeg", ".mpe", ".m2v", ".mts",
		".m2ts", ".vob", ".ogv", ".3gp", ".3g2", ".rm", ".rmvb", ".divx",
		".mxf":
		return "video"

	case ".mp3", ".m4a", ".m4b", ".m4r", ".aac", ".wav", ".wave", ".flac",
		".alac", ".ogg", ".oga", ".opus", ".wma", ".aif", ".aiff", ".aifc",
		".caf", ".amr", ".ape", ".wv", ".mka", ".ac3", ".dts", ".au",
		".mid", ".midi":
		return "audio"

	case ".pdf", ".ps", ".xps", ".oxps", ".djvu", ".djv", ".rtf",
		".doc", ".docx", ".docm", ".dot", ".dotx", ".dotm",
		".xls", ".xlsx", ".xlsm", ".xlsb", ".xlt", ".xltx", ".xltm",
		".ppt", ".pptx", ".pptm", ".pps", ".ppsx", ".ppsm",
		".pot", ".potx", ".potm",
		".odt", ".ott", ".ods", ".ots", ".odp", ".otp", ".odg",
		".pages", ".numbers", ".key",
		".vsd", ".vsdx", ".pub", ".one",
		".epub", ".mobi", ".azw", ".azw3", ".fb2":
		return "document"

	case ".zip", ".zipx", ".rar", ".7z", ".tar",
		".gz", ".tgz", ".bz2", ".tbz", ".tbz2", ".xz", ".txz",
		".zst", ".tzst", ".lz", ".lz4", ".lzma", ".tlz", ".br", ".z",
		".cab", ".arj", ".lzh", ".lha", ".cpio", ".ar", ".xar",
		".iso", ".dmg", ".jar", ".war", ".ear":
		return "archive"
	}

	return "other"
}
