package domain_test

import (
	"errors"
	"strings"
	"testing"

	"studioos/platform/internal/domain"
)

func TestCleanFilename(t *testing.T) {
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"brief.pdf", "brief.pdf", true},
		{"  RAFAL Brief v2.PDF ", "RAFAL Brief v2.PDF", true},
		{`C:\Users\studio\Desktop\brief.docx`, "brief.docx", true},
		{"../../etc/passwd.pdf", "passwd.pdf", true},
		{"موجز المشروع.pdf", "موجز المشروع.pdf", true},
		{"bad\x00name\n.pdf", "badname.pdf", true},
		{"plan.dwg", "plan.dwg", true},
		{"script.exe", "", false},
		{"archive.zip", "", false},
		{"vector.svg", "", false},
		{"noextension", "", false},
		{"", "", false},
		{strings.Repeat("a", 252) + ".pdf", "", false},
	}
	for _, tt := range tests {
		got, err := domain.CleanFilename(tt.in)
		if tt.ok && (err != nil || got != tt.want) {
			t.Errorf("CleanFilename(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
		if !tt.ok && !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("CleanFilename(%q) should be rejected, got %q", tt.in, got)
		}
	}
}

func TestDetectFileType(t *testing.T) {
	png := "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"
	tests := []struct {
		name, head, want string
	}{
		{"brief.pdf", "%PDF-1.7\n%", "application/pdf"},
		{"brief.docx", "PK\x03\x04\x14\x00", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{"boq.xlsx", "PK\x03\x04\x14\x00", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
		{"render.PNG", png, "image/png"},
		{"photo.jpg", "\xff\xd8\xff\xe0\x00\x10JFIF", "image/jpeg"},
		{"notes.txt", "Booth 6×9 m — ملاحظات", "text/plain"},
		{"plan.dwg", "AC1032\x00\x00", "image/vnd.dwg"},
		{"plan.dxf", "  0\nSECTION\n", "image/vnd.dxf"},
		{"cut.txt", "ok \xd9", "text/plain"},
	}
	for _, tt := range tests {
		got, err := domain.DetectFileType(tt.name, []byte(tt.head))
		if err != nil || got != tt.want {
			t.Errorf("DetectFileType(%q) = %q, %v; want %q", tt.name, got, err, tt.want)
		}
	}

	for _, bad := range []struct{ name, head string }{
		{"brief.pdf", "PK\x03\x04"},
		{"brief.docx", "%PDF-1.7"},
		{"render.png", "\xff\xd8\xff\xe0"},
		{"notes.txt", "MZ\x90\x00\x03\x00\x00\x00"},
		{"plan.dwg", "%PDF-1.7"},
		{"virus.exe", "MZ"},
	} {
		if _, err := domain.DetectFileType(bad.name, []byte(bad.head)); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s with %q content should be rejected", bad.name, bad.head)
		}
	}
}

func TestTitleFromFilename(t *testing.T) {
	if got := domain.TitleFromFilename("RAFAL brief v2.pdf"); got != "RAFAL brief v2" {
		t.Errorf("got %q", got)
	}
}
