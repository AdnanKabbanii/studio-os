package llm

import (
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
)

const (
	maxImageBytes   = 5 << 20
	maxPDFBytes     = 24 << 20
	maxBreakpoints  = 4
	unknownDocument = -1
)

var imageTypes = map[string]anthropic.Base64ImageSourceMediaType{
	"image/png":  anthropic.Base64ImageSourceMediaTypeImagePNG,
	"image/jpeg": anthropic.Base64ImageSourceMediaTypeImageJPEG,
	"image/webp": anthropic.Base64ImageSourceMediaTypeImageWebP,
	"image/gif":  anthropic.Base64ImageSourceMediaTypeImageGIF,
}

type Page struct {
	Number int64
	Text   string
}

// Document carries exactly one source: plain Text, Pages (one block per page, so citations name the page),
// or a PDF the model reads directly. Ref comes back in citations so the caller knows what was cited.
type Document struct {
	Ref        string
	Title      string
	Context    string
	Text       string
	Pages      []Page
	PDF        []byte
	Cite       bool
	CacheBreak bool
}

func (d Document) validate() error {
	sources := 0
	if strings.TrimSpace(d.Text) != "" {
		sources++
	}
	if len(d.Pages) > 0 {
		sources++
	}
	if len(d.PDF) > 0 {
		sources++
	}
	if sources != 1 {
		return fmt.Errorf("document %q needs exactly one of text, pages or a pdf", d.Title)
	}
	for _, p := range d.Pages {
		if strings.TrimSpace(p.Text) == "" {
			return fmt.Errorf("document %q has an empty page %d", d.Title, p.Number)
		}
	}
	if len(d.PDF) > maxPDFBytes {
		return fmt.Errorf("document %q is too large to send as a pdf", d.Title)
	}
	return nil
}

type Image struct {
	MediaType string
	Data      []byte
}

func (i Image) validate() error {
	if _, ok := imageTypes[i.MediaType]; !ok {
		return fmt.Errorf("image type %q isn't supported", i.MediaType)
	}
	if len(i.Data) == 0 || len(i.Data) > maxImageBytes {
		return fmt.Errorf("images must be between 1 byte and 5 MB")
	}
	return nil
}

// Pages are zero when the source has none (plain text).
type Citation struct {
	Ref       string
	Title     string
	CitedText string
	StartPage int64
	EndPage   int64
}

type Segment struct {
	Text      string
	Citations []Citation
}
