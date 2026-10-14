package extract

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"studioos/platform/internal/domain"
)

// Office files are zip archives; these limits stop a small upload from expanding into gigabytes.
const (
	maxZipEntries    = 5000
	maxUnzipped      = 64 << 20
	maxEntryUnzipped = 32 << 20
)

type archive struct {
	files    map[string]*zip.File
	unzipped int64
}

func openArchive(data []byte) (*archive, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errorf("open office file: %w", err)
	}
	if len(zr.File) > maxZipEntries {
		return nil, errorf("office file has %d parts", len(zr.File))
	}
	a := &archive{files: make(map[string]*zip.File, len(zr.File))}
	for _, f := range zr.File {
		a.files[f.Name] = f
	}
	return a, nil
}

func (a *archive) read(name string) ([]byte, error) {
	f, ok := a.files[name]
	if !ok {
		return nil, errorf("missing %s", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, errorf("open %s: %w", name, err)
	}
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(io.LimitReader(rc, maxEntryUnzipped+1))
	if err != nil {
		return nil, errorf("read %s: %w", name, err)
	}
	a.unzipped += int64(len(b))
	if len(b) > maxEntryUnzipped || a.unzipped > maxUnzipped {
		return nil, errorf("office file expands beyond the size limit")
	}
	return b, nil
}

// numbered lists parts like ppt/slides/slide12.xml in numeric order.
func (a *archive) numbered(dir, prefix string) []string {
	pattern := regexp.MustCompile(`^` + regexp.QuoteMeta(dir+"/"+prefix) + `(\d+)\.xml$`)
	type part struct {
		name string
		n    int
	}
	var parts []part
	for name := range a.files {
		if m := pattern.FindStringSubmatch(name); m != nil {
			n, _ := strconv.Atoi(m[1])
			parts = append(parts, part{name, n})
		}
	}
	slices.SortFunc(parts, func(x, y part) int { return x.n - y.n })
	names := make([]string, len(parts))
	for i, p := range parts {
		names[i] = p.name
	}
	return names
}

// paragraphs collects the text of <t> runs, starting a new line at each paragraph element.
func paragraphs(data []byte, paragraph string) (string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var b strings.Builder
	inText := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return b.String(), nil
		}
		if err != nil {
			return "", errorf("parse xml: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inText = true
			case "tab":
				b.WriteByte('\t')
			case "br", "cr":
				b.WriteByte('\n')
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case paragraph:
				b.WriteByte('\n')
			}
		case xml.CharData:
			if inText {
				b.Write(t)
			}
		}
	}
}

func docx(data []byte) (Result, error) {
	a, err := openArchive(data)
	if err != nil {
		return Result{}, err
	}
	body, err := a.read("word/document.xml")
	if err != nil {
		return Result{}, err
	}
	text, err := paragraphs(body, "p")
	if err != nil {
		return Result{}, err
	}
	return sections(text), nil
}

func pptx(data []byte) (Result, error) {
	a, err := openArchive(data)
	if err != nil {
		return Result{}, err
	}
	slides := a.numbered("ppt/slides", "slide")
	r := Result{Unit: domain.UnitSlide, Count: int64(len(slides))}
	for i, name := range slides {
		body, err := a.read(name)
		if err != nil {
			return Result{}, err
		}
		text, err := paragraphs(body, "p")
		if err != nil {
			return Result{}, err
		}
		r.Pages = append(r.Pages, Page{Number: int64(i + 1), Text: text})
	}
	return r, nil
}

type xlsxSST struct {
	Items []struct {
		T    string `xml:"t"`
		Runs []struct {
			T string `xml:"t"`
		} `xml:"r"`
	} `xml:"si"`
}

type xlsxSheet struct {
	Rows []struct {
		Cells []struct {
			Type   string `xml:"t,attr"`
			Value  string `xml:"v"`
			Inline struct {
				T string `xml:"t"`
			} `xml:"is"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

type xlsxWorkbook struct {
	Sheets []struct {
		Name string `xml:"name,attr"`
	} `xml:"sheets>sheet"`
}

// xlsx writes each sheet as tab-separated rows; formulas contribute their last calculated value.
func xlsx(data []byte) (Result, error) {
	a, err := openArchive(data)
	if err != nil {
		return Result{}, err
	}
	var shared []string
	if _, ok := a.files["xl/sharedStrings.xml"]; ok {
		raw, err := a.read("xl/sharedStrings.xml")
		if err != nil {
			return Result{}, err
		}
		var sst xlsxSST
		if err := xml.Unmarshal(raw, &sst); err != nil {
			return Result{}, errorf("parse shared strings: %w", err)
		}
		for _, it := range sst.Items {
			s := it.T
			for _, r := range it.Runs {
				s += r.T
			}
			shared = append(shared, s)
		}
	}
	var names []string
	if raw, err := a.read("xl/workbook.xml"); err == nil {
		var wb xlsxWorkbook
		if xml.Unmarshal(raw, &wb) == nil {
			for _, s := range wb.Sheets {
				names = append(names, s.Name)
			}
		}
	}
	sheets := a.numbered("xl/worksheets", "sheet")
	r := Result{Unit: domain.UnitSheet, Count: int64(len(sheets))}
	for i, name := range sheets {
		raw, err := a.read(name)
		if err != nil {
			return Result{}, err
		}
		var sh xlsxSheet
		if err := xml.Unmarshal(raw, &sh); err != nil {
			return Result{}, errorf("parse %s: %w", path.Base(name), err)
		}
		var b strings.Builder
		if i < len(names) {
			b.WriteString(names[i] + "\n")
		}
		for _, row := range sh.Rows {
			cells := make([]string, 0, len(row.Cells))
			for _, c := range row.Cells {
				v := c.Value
				switch c.Type {
				case "s":
					if idx, err := strconv.Atoi(c.Value); err == nil && idx >= 0 && idx < len(shared) {
						v = shared[idx]
					}
				case "inlineStr":
					v = c.Inline.T
				}
				cells = append(cells, strings.TrimSpace(v))
			}
			if line := strings.TrimRight(strings.Join(cells, "\t"), "\t"); line != "" {
				b.WriteString(line + "\n")
			}
		}
		r.Pages = append(r.Pages, Page{Number: int64(i + 1), Text: b.String()})
	}
	return r, nil
}
