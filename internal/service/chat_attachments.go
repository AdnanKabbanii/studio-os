package service

import (
	"context"
	"io"

	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/store"
)

// UploadChatAttachment stores a file before its message is sent; the message then claims it.
func (s *Service) UploadChatAttachment(ctx context.Context, actor domain.Actor, f FileUpload) (store.ChatAttachment, error) {
	info, err := inspect(f)
	if err != nil {
		return store.ChatAttachment{}, err
	}
	info.text = s.extractor.Extract(ctx, info.mimeType, info.data)
	key, err := s.upload(ctx, "chat", info)
	if err != nil {
		return store.ChatAttachment{}, err
	}
	var a store.ChatAttachment
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		a, err = q.CreateChatAttachment(ctx, store.CreateChatAttachmentParams{
			OwnerID: actor.UserID, StorageKey: key, Filename: info.filename, MimeType: info.mimeType,
			SizeBytes: int64(len(info.data)), Sha256: info.sha256,
			TextStatus: info.text.Status, TextUnit: textUnit(info.text.Unit), PageCount: info.text.Count,
		})
		if err != nil || len(info.text.Pages) == 0 {
			return err
		}
		rows := make([]store.InsertChatAttachmentPagesParams, len(info.text.Pages))
		for i, p := range info.text.Pages {
			rows[i] = store.InsertChatAttachmentPagesParams{AttachmentID: a.ID, PageNumber: p.Number, Text: p.Text}
		}
		_, err = q.InsertChatAttachmentPages(ctx, rows)
		return err
	})
	if err != nil {
		return store.ChatAttachment{}, store.Classify(err)
	}
	return a, nil
}

func (s *Service) OpenChatAttachment(ctx context.Context, actor domain.Actor, id uuid.UUID) (store.ChatAttachment, io.ReadCloser, error) {
	if s.blobs == nil {
		return store.ChatAttachment{}, nil, ErrStorageUnavailable
	}
	a, err := store.New(s.pool).GetChatAttachment(ctx, store.GetChatAttachmentParams{ID: id, OwnerID: actor.UserID})
	if err != nil {
		return store.ChatAttachment{}, nil, store.Classify(err)
	}
	rc, err := s.blobs.Get(ctx, a.StorageKey)
	if err != nil {
		return store.ChatAttachment{}, nil, err
	}
	return a, rc, nil
}
