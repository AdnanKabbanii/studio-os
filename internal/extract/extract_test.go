package extract_test

import (
	"context"
	"strings"
	"testing"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/extract"
	"studioos/platform/internal/testfiles"
)

var ex = extract.New()

func makePDF(pages ...string) []byte {
	return testfiles.PDF(pages...)
}

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	b, err := testfiles.Zip(files)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func numbers(r extract.Result) []int64 {
	var n []int64
	for _, p := range r.Pages {
		n = append(n, p.Number)
	}
	return n
}

func TestPDFKeepsPageNumbersAndSkipsBlankPages(t *testing.T) {
	r := ex.Extract(context.Background(), "application/pdf", makePDF("Brief intake checklist", "", "Exit criteria 85 percent"))
	if r.Status != domain.TextExtracted || r.Unit != domain.UnitPage || r.Count != 3 {
		t.Fatalf("result = %+v", r)
	}
	if got := numbers(r); len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Errorf("pages = %v, want [1 3]", got)
	}
	if !strings.Contains(r.Pages[1].Text, "Exit criteria 85 percent") {
		t.Errorf("page 3 text = %q", r.Pages[1].Text)
	}
}

func TestBrokenAndUnreadableFiles(t *testing.T) {
	if r := ex.Extract(context.Background(), "application/pdf", []byte("%PDF-1.4 not really")); r.Status != domain.TextFailed {
		t.Errorf("broken pdf: %+v", r)
	}
	if r := ex.Extract(context.Background(), "application/pdf", makePDF("", "")); r.Status != domain.TextEmpty || r.Count != 2 {
		t.Errorf("scanned-looking pdf: %+v", r)
	}
	for _, mime := range []string{"image/png", "image/vnd.dwg", "image/vnd.dxf"} {
		if r := ex.Extract(context.Background(), mime, []byte("x")); r.Status != domain.TextUnsupported {
			t.Errorf("%s: %+v", mime, r)
		}
	}
	if r := ex.Extract(context.Background(), "application/vnd.openxmlformats-officedocument.wordprocessingml.document", []byte("PK\x03\x04junk")); r.Status != domain.TextFailed {
		t.Errorf("broken docx: %+v", r)
	}
}

func TestDocx(t *testing.T) {
	doc := `<w:document xmlns:w="w"><w:body>
		<w:p><w:r><w:t>Client:</w:t></w:r><w:r><w:tab/><w:t>RAFAL</w:t></w:r></w:p>
		<w:p><w:r><w:t xml:space="preserve">Stand size </w:t></w:r><w:r><w:t>6 × 9 m</w:t></w:r></w:p>
		<w:p><w:r><w:t>الموعد النهائي</w:t></w:r></w:p>
	</w:body></w:document>`
	r := ex.Extract(context.Background(), "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		makeZip(t, map[string]string{"word/document.xml": doc}))
	if r.Status != domain.TextExtracted || r.Unit != domain.UnitSection {
		t.Fatalf("result = %+v", r)
	}
	want := "Client: RAFAL\nStand size 6 × 9 m\nالموعد النهائي"
	if r.Pages[0].Text != want {
		t.Errorf("text = %q, want %q", r.Pages[0].Text, want)
	}
}

func TestPptxSlidesInNumericOrder(t *testing.T) {
	slide := func(s string) string {
		return `<p:sld xmlns:p="p" xmlns:a="a"><a:p><a:r><a:t>` + s + `</a:t></a:r></a:p></p:sld>`
	}
	r := ex.Extract(context.Background(), "application/vnd.openxmlformats-officedocument.presentationml.presentation",
		makeZip(t, map[string]string{
			"ppt/slides/slide10.xml": slide("Ten"),
			"ppt/slides/slide2.xml":  slide("Two"),
			"ppt/slides/slide1.xml":  slide("One"),
		}))
	var texts []string
	for _, p := range r.Pages {
		texts = append(texts, p.Text)
	}
	if r.Unit != domain.UnitSlide || strings.Join(texts, ",") != "One,Two,Ten" {
		t.Errorf("slides = %v (%+v)", texts, r)
	}
}

func TestXlsx(t *testing.T) {
	r := ex.Extract(context.Background(), "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		makeZip(t, map[string]string{
			"xl/workbook.xml":      `<workbook><sheets><sheet name="BOQ"/></sheets></workbook>`,
			"xl/sharedStrings.xml": `<sst><si><t>Item</t></si><si><t>Qty</t></si><si><r><t>Back</t></r><r><t>wall</t></r></si></sst>`,
			"xl/worksheets/sheet1.xml": `<worksheet><sheetData>
				<row><c t="s"><v>0</v></c><c t="s"><v>1</v></c></row>
				<row><c t="s"><v>2</v></c><c><v>4</v></c></row>
				<row><c t="inlineStr"><is><t>Carpet</t></is></c><c><v>54</v></c></row>
			</sheetData></worksheet>`,
		}))
	want := "BOQ\nItem Qty\nBackwall 4\nCarpet 54"
	if r.Unit != domain.UnitSheet || len(r.Pages) != 1 || r.Pages[0].Text != want {
		t.Errorf("sheet = %+v, want %q", r, want)
	}
}

func TestLongTextIsSplitIntoSections(t *testing.T) {
	para := strings.Repeat("Exhibition phase gate criteria. ", 60)
	text := strings.Repeat(para+"\n\n", 6)
	r := ex.Extract(context.Background(), "text/plain", []byte(text))
	if r.Unit != domain.UnitSection || len(r.Pages) < 3 {
		t.Fatalf("sections = %d", len(r.Pages))
	}
	for _, p := range r.Pages {
		if n := len([]rune(p.Text)); n > 3000 {
			t.Errorf("section %d has %d characters", p.Number, n)
		}
	}
}

func TestArabicPresentationFormsBecomeLetters(t *testing.T) {
	r := ex.Extract(context.Background(), "text/plain", []byte("ﻣﺮﺣﺒﺎ   بكم\r\n\r\n\r\n\r\nAcme"))
	if got := r.Pages[0].Text; got != "مرحبا بكم\n\nAcme" {
		t.Errorf("got %q", got)
	}
}

func TestZipBombsAreRefused(t *testing.T) {
	huge := strings.Repeat("A", 40<<20)
	r := ex.Extract(context.Background(), "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		makeZip(t, map[string]string{"word/document.xml": "<w:document><w:p><w:t>" + huge + "</w:t></w:p></w:document>"}))
	if r.Status != domain.TextFailed {
		t.Errorf("an oversized document part must be refused, got %s", r.Status)
	}
}
