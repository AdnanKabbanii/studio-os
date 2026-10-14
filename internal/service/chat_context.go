package service

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/llm"
	"studioos/platform/internal/store"
)

const (
	// About 175k tokens of library and project text: well inside the context window, and cached.
	maxReferenceRunes = 700_000
	maxNativePDFPages = 100
	maxNativePDFBytes = 20 << 20
	maxNativeImage    = 5 << 20
)

type CitationSource string

const (
	sourceLibrary    CitationSource = "library"
	sourceProject    CitationSource = "project"
	sourceAttachment CitationSource = "attachment"
)

func AllCitationSources() []CitationSource {
	return []CitationSource{sourceLibrary, sourceProject, sourceAttachment}
}

// citedSource is what the UI needs to link a citation back to the file and page.
type citedSource struct {
	Kind         CitationSource
	DocumentID   *uuid.UUID
	Version      int64
	AttachmentID *uuid.UUID
	Title        string
	Unit         domain.TextUnit
}

type segmentJSON struct {
	Text  string `json:"text"`
	Cites []int  `json:"cites,omitempty"`
}

type citationJSON struct {
	N            int             `json:"n"`
	Source       CitationSource  `json:"source"`
	DocumentID   *uuid.UUID      `json:"document_id,omitempty"`
	Version      int64           `json:"version,omitempty"`
	AttachmentID *uuid.UUID      `json:"attachment_id,omitempty"`
	Title        string          `json:"title"`
	Unit         domain.TextUnit `json:"unit,omitempty"`
	StartPage    int64           `json:"start_page,omitempty"`
	EndPage      int64           `json:"end_page,omitempty"`
	CitedText    string          `json:"cited_text"`
}

func (s *Service) buildChatRequest(ctx context.Context, conv Conversation) (llm.Request, map[string]citedSource, error) {
	sources := map[string]citedSource{}
	q := store.New(s.pool)
	settings, err := s.Settings(ctx)
	if err != nil {
		return llm.Request{}, nil, err
	}
	route := chatRoute(settings.OrganisationName)
	library := store.ListKnowledgePagesParams{}
	readLibrary := true
	if conv.AssistantVersionID != nil {
		v, err := q.GetAssistantVersionForChat(ctx, *conv.AssistantVersionID)
		if err != nil {
			return llm.Request{}, nil, store.Classify(err)
		}
		route = assistantRoute(v, settings.OrganisationName)
		switch v.Knowledge {
		case domain.KnowledgeLibrary:
		case domain.KnowledgeSelected:
			ids, err := q.ListAssistantVersionDocumentIDs(ctx, v.ID)
			if err != nil {
				return llm.Request{}, nil, store.Classify(err)
			}
			library.DocumentIds = ids
		case domain.KnowledgeNone:
			readLibrary = false
		}
	}
	var refs []llm.Document
	budget := maxReferenceRunes
	if readLibrary {
		pages, err := q.ListKnowledgePages(ctx, library)
		if err != nil {
			return llm.Request{}, nil, store.Classify(err)
		}
		refs = knowledgeDocuments(pages, sourceLibrary, "Company library", settings.Location(), sources, &budget)
		if len(refs) > 0 {
			refs[len(refs)-1].CacheBreak = true
		}
	}
	if conv.ProjectID != nil {
		project, err := q.ListKnowledgePages(ctx, store.ListKnowledgePagesParams{ProjectID: conv.ProjectID})
		if err != nil {
			return llm.Request{}, nil, store.Classify(err)
		}
		refs = append(refs, knowledgeDocuments(project, sourceProject, "Project "+conv.ProjectCode, settings.Location(), sources, &budget)...)
	}

	turns, err := s.chatTurns(ctx, conv, sources)
	if err != nil {
		return llm.Request{}, nil, err
	}
	return llm.Request{Route: route, Reference: refs, Turns: turns, ProjectID: conv.ProjectID, CacheConversation: true}, sources, nil
}

// knowledgeDocuments groups pages into one cited document per version, oldest first, until the budget runs out.
func knowledgeDocuments(rows []store.ListKnowledgePagesRow, kind CitationSource, label string, loc *time.Location, sources map[string]citedSource, budget *int) []llm.Document {
	var docs []llm.Document
	for i := 0; i < len(rows); {
		r := rows[i]
		doc := llm.Document{
			Ref:     "doc:" + r.VersionID.String(),
			Title:   r.Title,
			Cite:    true,
			Context: fmt.Sprintf("%s · %s · version %d, %s", label, r.Kind, r.Version, r.VersionAt.In(loc).Format("2 Jan 2006")),
		}
		size := 0
		for ; i < len(rows) && rows[i].VersionID == r.VersionID; i++ {
			doc.Pages = append(doc.Pages, llm.Page{Number: rows[i].PageNumber, Text: rows[i].Text})
			size += utf8.RuneCountInString(rows[i].Text)
		}
		if size > *budget {
			continue
		}
		*budget -= size
		unit := domain.UnitPage
		if r.TextUnit != nil {
			unit = *r.TextUnit
		}
		id := r.DocumentID
		sources[doc.Ref] = citedSource{Kind: kind, DocumentID: &id, Version: r.Version, Title: r.Title, Unit: unit}
		docs = append(docs, doc)
	}
	return docs
}

func (s *Service) chatTurns(ctx context.Context, conv Conversation, sources map[string]citedSource) ([]llm.Turn, error) {
	byMessage := map[uuid.UUID][]store.ChatAttachment{}
	var textIDs []uuid.UUID
	for _, a := range conv.Attachments {
		if a.MessageID != nil {
			byMessage[*a.MessageID] = append(byMessage[*a.MessageID], a)
		}
		if a.TextStatus == domain.TextExtracted {
			textIDs = append(textIDs, a.ID)
		}
	}
	pages := map[uuid.UUID][]llm.Page{}
	if len(textIDs) > 0 {
		rows, err := store.New(s.pool).ListAttachmentPages(ctx, textIDs)
		if err != nil {
			return nil, store.Classify(err)
		}
		for _, r := range rows {
			pages[r.AttachmentID] = append(pages[r.AttachmentID], llm.Page{Number: r.PageNumber, Text: r.Text})
		}
	}

	var turns []llm.Turn
	for _, m := range conv.Messages {
		switch m.Role {
		case domain.MessageAssistant:
			if m.Content != "" {
				turns = append(turns, llm.Turn{Role: llm.RoleAssistant, Text: m.Content})
			}
		case domain.MessageUser:
			turn := llm.Turn{Role: llm.RoleUser}
			var notes []string
			for _, a := range byMessage[m.ID] {
				note, err := s.attachToTurn(ctx, &turn, a, pages[a.ID], sources)
				if err != nil {
					return nil, err
				}
				if note != "" {
					notes = append(notes, note)
				}
			}
			var text strings.Builder
			if m.Context != nil {
				text.WriteString("<context>" + *m.Context + "</context>\n\n")
			}
			for _, n := range notes {
				text.WriteString(n + "\n")
			}
			text.WriteString(m.Content)
			turn.Text = strings.TrimSpace(text.String())
			turns = append(turns, turn)
		}
	}
	return turns, nil
}

// attachToTurn gives Claude the best form of a file it can read: the PDF or image itself when small enough,
// otherwise the extracted text. Files it can't read become a note, so the assistant can say so.
func (s *Service) attachToTurn(ctx context.Context, turn *llm.Turn, a store.ChatAttachment, pages []llm.Page, sources map[string]citedSource) (string, error) {
	ref := "att:" + a.ID.String()
	id := a.ID
	unit := domain.UnitPage
	if a.TextUnit != nil {
		unit = *a.TextUnit
	}
	sources[ref] = citedSource{Kind: sourceAttachment, AttachmentID: &id, Title: a.Filename, Unit: unit}

	switch {
	case isImage(a.MimeType) && a.SizeBytes <= maxNativeImage:
		data, err := s.readBlob(ctx, a.StorageKey)
		if err != nil {
			return "", err
		}
		turn.Images = append(turn.Images, llm.Image{MediaType: a.MimeType, Data: data})
		return fmt.Sprintf("[Attached image: %s]", a.Filename), nil
	case a.MimeType == "application/pdf" && a.PageCount <= maxNativePDFPages && a.SizeBytes <= maxNativePDFBytes:
		data, err := s.readBlob(ctx, a.StorageKey)
		if err != nil {
			return "", err
		}
		turn.Documents = append(turn.Documents, llm.Document{Ref: ref, Title: a.Filename, PDF: data, Cite: true})
		return "", nil
	case len(pages) > 0:
		turn.Documents = append(turn.Documents, llm.Document{Ref: ref, Title: a.Filename, Pages: pages, Cite: true})
		return "", nil
	}
	reason := "it has no readable text"
	switch a.TextStatus {
	case domain.TextUnsupported:
		reason = "this kind of file can't be read yet"
	case domain.TextFailed:
		reason = "the file couldn't be opened"
	case domain.TextEmpty, domain.TextExtracted:
	}
	return fmt.Sprintf("[Attached file %q: you can't read it, because %s. Tell the person if they ask about it.]", a.Filename, reason), nil
}

func isImage(mime string) bool {
	switch mime {
	case "image/png", "image/jpeg", "image/webp":
		return true
	}
	return false
}

func (s *Service) readBlob(ctx context.Context, key string) ([]byte, error) {
	if s.blobs == nil {
		return nil, ErrStorageUnavailable
	}
	rc, err := s.blobs.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, domain.MaxUploadBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read attachment: %w", err)
	}
	return data, nil
}

// encodeCitations numbers each distinct source passage once, in order of first use.
func encodeCitations(segs []llm.Segment, sources map[string]citedSource) ([]segmentJSON, []citationJSON) {
	type key struct {
		ref        string
		start, end int64
		text       string
	}
	numbers := map[key]int{}
	segments := make([]segmentJSON, 0, len(segs))
	citations := []citationJSON{}
	for _, seg := range segs {
		out := segmentJSON{Text: seg.Text}
		for _, c := range seg.Citations {
			src, ok := sources[c.Ref]
			if !ok {
				continue
			}
			k := key{c.Ref, c.StartPage, c.EndPage, c.CitedText}
			n, seen := numbers[k]
			if !seen {
				n = len(citations) + 1
				numbers[k] = n
				citations = append(citations, citationJSON{
					N: n, Source: src.Kind, DocumentID: src.DocumentID, Version: src.Version, AttachmentID: src.AttachmentID,
					Title: src.Title, Unit: src.Unit, StartPage: c.StartPage, EndPage: c.EndPage, CitedText: c.CitedText,
				})
			}
			out.Cites = append(out.Cites, n)
		}
		segments = append(segments, out)
	}
	return segments, citations
}
