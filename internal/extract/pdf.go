package extract

import (
	"context"
	"sync"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"

	"studioos/platform/internal/domain"
)

const maxPDFPages = 1000

// pdfEngine runs PDFium (Chrome's PDF engine) as WebAssembly: no C compiler, same text in Arabic and English.
// Starting it costs a few seconds, so one engine is shared by the whole process and started on first use.
var sharedPDF = &pdfEngine{}

type pdfEngine struct {
	once     sync.Once
	pool     pdfium.Pool
	instance pdfium.Pdfium
	initErr  error
	mu       sync.Mutex
}

func (e *pdfEngine) start() error {
	e.once.Do(func() {
		pool, err := webassembly.Init(webassembly.Config{MinIdle: 1, MaxIdle: 1, MaxTotal: 1})
		if err != nil {
			e.initErr = errorf("start pdfium: %w", err)
			return
		}
		instance, err := pool.GetInstance(time.Minute)
		if err != nil {
			_ = pool.Close()
			e.initErr = errorf("pdfium instance: %w", err)
			return
		}
		e.pool, e.instance = pool, instance
	})
	return e.initErr
}

func (e *pdfEngine) close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.pool == nil {
		return nil
	}
	return e.pool.Close()
}

func (e *pdfEngine) extract(ctx context.Context, data []byte) (Result, error) {
	if err := e.start(); err != nil {
		return Result{}, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	doc, err := e.instance.OpenDocument(&requests.OpenDocument{File: &data})
	if err != nil {
		return Result{}, errorf("open pdf: %w", err)
	}
	defer func() {
		_, _ = e.instance.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	}()
	count, err := e.instance.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil {
		return Result{}, errorf("count pages: %w", err)
	}
	if count.PageCount > maxPDFPages {
		return Result{}, errorf("pdf has %d pages, more than %d", count.PageCount, maxPDFPages)
	}
	r := Result{Unit: domain.UnitPage, Count: int64(count.PageCount)}
	for i := range count.PageCount {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		page, err := e.instance.GetPageText(&requests.GetPageText{
			Page: requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: i}},
		})
		if err != nil {
			return Result{}, errorf("page %d: %w", i+1, err)
		}
		r.Pages = append(r.Pages, Page{Number: int64(i + 1), Text: page.Text})
	}
	return r, nil
}
