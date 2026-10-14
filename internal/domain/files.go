package domain

import (
	"bytes"
	"net/http"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxUploadBytes = 50 << 20

type fileType struct {
	mime  string
	magic func(head []byte) bool
}

func prefix(p string) func([]byte) bool {
	return func(head []byte) bool { return bytes.HasPrefix(head, []byte(p)) }
}

func sniffed(mime string) func([]byte) bool {
	return func(head []byte) bool { return strings.HasPrefix(http.DetectContentType(head), mime) }
}

// Office files are zip archives, and DXF is plain text, so the extension picks the type once the bytes look right.
var fileTypes = map[string]fileType{
	".pdf":  {"application/pdf", prefix("%PDF-")},
	".docx": {"application/vnd.openxmlformats-officedocument.wordprocessingml.document", prefix("PK\x03\x04")},
	".xlsx": {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", prefix("PK\x03\x04")},
	".pptx": {"application/vnd.openxmlformats-officedocument.presentationml.presentation", prefix("PK\x03\x04")},
	".png":  {"image/png", sniffed("image/png")},
	".jpg":  {"image/jpeg", sniffed("image/jpeg")},
	".jpeg": {"image/jpeg", sniffed("image/jpeg")},
	".webp": {"image/webp", sniffed("image/webp")},
	".txt":  {"text/plain", utf8Text},
	".csv":  {"text/csv", utf8Text},
	".dxf":  {"image/vnd.dxf", utf8Text},
	".dwg":  {"image/vnd.dwg", prefix("AC10")},
}

func utf8Text(head []byte) bool {
	for len(head) > 0 {
		r, size := utf8.DecodeRune(head)
		if r == utf8.RuneError && size == 1 {
			// A multi-byte character may be cut off at the end of the sniffed bytes.
			return len(head) < utf8.UTFMax && !utf8.FullRune(head)
		}
		if r == 0 {
			return false
		}
		head = head[size:]
	}
	return true
}

func AllowedExtensions() []string {
	exts := make([]string, 0, len(fileTypes))
	for ext := range fileTypes {
		exts = append(exts, ext)
	}
	return exts
}

// CleanFilename keeps only the base name, without control characters, and requires an allowed extension.
func CleanFilename(name string) (string, error) {
	name = strings.ReplaceAll(name, `\`, "/")
	name = path.Base(strings.TrimSpace(name))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	switch {
	case name == "" || name == "." || name == "/":
		return "", invalid("file", "missing file name")
	case utf8.RuneCountInString(name) > 255:
		return "", invalid("file", "file name is longer than 255 characters")
	}
	if _, ok := fileTypes[strings.ToLower(path.Ext(name))]; !ok {
		return "", invalid("file", "this file type isn't accepted")
	}
	return name, nil
}

// DetectFileType returns the stored media type, or an error when the bytes don't match the extension.
func DetectFileType(filename string, head []byte) (string, error) {
	ft, ok := fileTypes[strings.ToLower(path.Ext(filename))]
	if !ok {
		return "", invalid("file", "this file type isn't accepted")
	}
	if !ft.magic(head) {
		return "", invalid("file", "the file's content doesn't match its type")
	}
	return ft.mime, nil
}

func ParseDocumentKind(s string) (DocumentKind, error) {
	return parse("kind", s, AllDocumentKinds())
}

// TitleFromFilename is the default title: the file name without its extension.
func TitleFromFilename(filename string) string {
	return strings.TrimSpace(strings.TrimSuffix(filename, path.Ext(filename)))
}
