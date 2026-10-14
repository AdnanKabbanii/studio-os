package brief

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

type Page struct {
	Number int64
	Text   string
}

// Document is what the check reads. Number is the document's position as shown to the model, from 1.
type Document struct {
	Number int64
	Title  string
	Pages  []Page
}

type Evidence struct {
	Document int64  `json:"document"`
	Page     int64  `json:"page"`
	Quote    string `json:"quote"`
}

const minQuoteRunes = 3

var arabicFolds = map[rune]rune{
	'أ': 'ا', 'إ': 'ا', 'آ': 'ا', 'ٱ': 'ا',
	'ى': 'ي', 'ة': 'ه', 'ؤ': 'و', 'ئ': 'ي',
}

var punctuationFolds = map[rune]rune{
	'‘': '\'', '’': '\'', '‚': '\'', '“': '"', '”': '"', '„': '"', '«': '"', '»': '"',
	'–': '-', '—': '-', '−': '-', '،': ',', '؛': ';',
}

// normalize folds what a faithful quote may still change: spacing, case, Arabic diacritics, letter
// variants and kashida, and typographic punctuation.
func normalize(s string) string {
	s = norm.NFKC.String(s)
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Mn, r), r == 'ـ', r >= 0x200B && r <= 0x200F, r == 0xFEFF:
			continue
		case unicode.IsSpace(r):
			space = true
			continue
		}
		if f, ok := arabicFolds[r]; ok {
			r = f
		} else if f, ok := punctuationFolds[r]; ok {
			r = f
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// quoteParts splits a quote at ellipses, so "Budget ... SAR 400,000" matches its two ends in order.
func quoteParts(quote string) []string {
	quote = strings.ReplaceAll(quote, "…", "...")
	var parts []string
	for _, p := range strings.Split(quote, "...") {
		if p = normalize(p); p != "" {
			parts = append(parts, p)
		}
	}
	return parts
}

func contains(text string, parts []string) bool {
	for _, p := range parts {
		i := strings.Index(text, p)
		if i < 0 {
			return false
		}
		text = text[i+len(p):]
	}
	return true
}

type normalizedPage struct {
	document, page int64
	text           string
}

type corpus []normalizedPage

func newCorpus(docs []Document) corpus {
	var c corpus
	for _, d := range docs {
		for _, p := range d.Pages {
			c = append(c, normalizedPage{document: d.Number, page: p.Number, text: normalize(p.Text)})
		}
	}
	return c
}

// locate finds the quote, trying the cited page first, then the cited document, then everything, and
// returns the evidence with its real location. A quote that isn't in the material is not evidence.
func (c corpus) locate(ev Evidence) (Evidence, bool) {
	parts := quoteParts(ev.Quote)
	n := 0
	for _, p := range parts {
		n += utf8.RuneCountInString(p)
	}
	if n < minQuoteRunes {
		return Evidence{}, false
	}
	tries := []func(normalizedPage) bool{
		func(p normalizedPage) bool { return p.document == ev.Document && p.page == ev.Page },
		func(p normalizedPage) bool { return p.document == ev.Document },
		func(normalizedPage) bool { return true },
	}
	for _, match := range tries {
		for _, p := range c {
			if match(p) && contains(p.text, parts) {
				return Evidence{Document: p.document, Page: p.page, Quote: strings.TrimSpace(ev.Quote)}, true
			}
		}
	}
	return Evidence{}, false
}
