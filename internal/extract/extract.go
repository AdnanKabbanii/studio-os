package extract

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"studioos/platform/internal/domain"
)

type Page struct {
	Number int64
	Text   string
}

// Result keeps only pages with text, each with its original number, so citations point at the right page.
type Result struct {
	Status domain.TextStatus
	Unit   domain.TextUnit
	Count  int64
	Pages  []Page
}

func (r Result) Chars() int {
	n := 0
	for _, p := range r.Pages {
		n += utf8.RuneCountInString(p.Text)
	}
	return n
}

const (
	sectionRunes = 3000
	maxPageRunes = 100_000
)

type Extractor struct {
	pdf *pdfEngine
}

func New() *Extractor {
	return &Extractor{pdf: sharedPDF}
}

// Close stops the shared PDF engine; call it once, when the process shuts down.
func (e *Extractor) Close() error {
	return e.pdf.close()
}

// Extract never fails the upload: a file we can't read is stored with domain.TextFailed and shown as unreadable.
func (e *Extractor) Extract(ctx context.Context, mimeType string, data []byte) Result {
	var (
		r   Result
		err error
	)
	switch mimeType {
	case "application/pdf":
		r, err = e.pdf.extract(ctx, data)
	case "application/vnd.openxmlformats-officedocument.wordprocessingml.document":
		r, err = docx(data)
	case "application/vnd.openxmlformats-officedocument.presentationml.presentation":
		r, err = pptx(data)
	case "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":
		r, err = xlsx(data)
	case "text/plain", "text/csv":
		r = sections(string(data))
	default:
		return Result{Status: domain.TextUnsupported}
	}
	if err != nil {
		return Result{Status: domain.TextFailed}
	}
	return finish(r)
}

var (
	spaceRun = regexp.MustCompile(`[ \t\x{00A0}]+`)
	blankRun = regexp.MustCompile(`\n{3,}`)
)

// clean turns Arabic presentation forms back into letters (NFKC) and tidies whitespace.
func clean(s string) string {
	s = norm.NFKC.String(strings.ToValidUTF8(s, ""))
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\x00", "")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(spaceRun.ReplaceAllString(l, " "))
	}
	return strings.TrimSpace(blankRun.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}

func finish(r Result) Result {
	kept := r.Pages[:0]
	for _, p := range r.Pages {
		p.Text = clean(p.Text)
		if utf8.RuneCountInString(p.Text) > maxPageRunes {
			p.Text = string([]rune(p.Text)[:maxPageRunes]) + "\n[…truncated]"
		}
		if p.Text != "" {
			kept = append(kept, p)
		}
	}
	r.Pages = kept
	if r.Count == 0 {
		r.Count = int64(len(kept))
	}
	r.Status = domain.TextExtracted
	if len(kept) == 0 {
		r.Status = domain.TextEmpty
	}
	return r
}

// sections splits long plain text into roughly equal parts at paragraph or line breaks.
func sections(text string) Result {
	text = clean(text)
	r := Result{Unit: domain.UnitSection}
	for n := int64(1); text != ""; n++ {
		cut := len(text)
		if utf8.RuneCountInString(text) > sectionRunes {
			cut = breakNear(text, sectionRunes)
		}
		r.Pages = append(r.Pages, Page{Number: n, Text: text[:cut]})
		text = strings.TrimSpace(text[cut:])
	}
	r.Count = int64(len(r.Pages))
	return r
}

func breakNear(text string, runes int) int {
	limit := 0
	for i := range text {
		if runes == 0 {
			limit = i
			break
		}
		runes--
	}
	if limit == 0 {
		return len(text)
	}
	for _, sep := range []string{"\n\n", "\n", ". ", " "} {
		if i := strings.LastIndex(text[:limit], sep); i > limit/2 {
			return i + len(sep)
		}
	}
	return limit
}

func errorf(format string, args ...any) error {
	return fmt.Errorf("extract: "+format, args...)
}
