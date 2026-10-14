package llm

import (
	"context"
	"encoding/base64"

	"github.com/anthropics/anthropic-sdk-go"

	"studioos/platform/internal/reqctx"
)

// params also returns the documents in the order the API numbers them, so citations can be mapped back.
func (c *Client) params(ctx context.Context, req Request, model string) (anthropic.MessageNewParams, []Document) {
	system := anthropic.TextBlockParam{Text: req.Route.System}
	if len(req.Reference) == 0 {
		system.CacheControl = anthropic.NewCacheControlEphemeralParam()
	}
	msgs, docs := messages(req)
	p := anthropic.MessageNewParams{
		Model:     model,
		MaxTokens: req.Route.MaxTokens,
		System:    []anthropic.TextBlockParam{system},
		Messages:  msgs,
		OutputConfig: anthropic.OutputConfigParam{
			Effort: anthropic.OutputConfigEffort(req.Route.Effort),
		},
	}
	if req.Route.Schema != nil {
		p.OutputConfig.Format = anthropic.JSONOutputFormatParam{Schema: req.Route.Schema}
	}
	if actor, ok := reqctx.Actor(ctx); ok {
		p.Metadata.UserID = anthropic.String(actor.UserID.String())
	}
	return p, docs
}

func messages(req Request) ([]anthropic.MessageParam, []Document) {
	out := make([]anthropic.MessageParam, 0, len(req.Turns))
	var docs []Document
	for i, t := range req.Turns {
		var blocks []anthropic.ContentBlockParamUnion
		if i == 0 {
			for j, d := range req.Reference {
				blocks = append(blocks, documentBlock(d, d.CacheBreak || j == len(req.Reference)-1))
				docs = append(docs, d)
			}
		}
		for _, d := range t.Documents {
			blocks = append(blocks, documentBlock(d, false))
			docs = append(docs, d)
		}
		for _, img := range t.Images {
			blocks = append(blocks, imageBlock(img))
		}
		if t.Text != "" {
			blocks = append(blocks, anthropic.NewTextBlock(t.Text))
		}
		if req.CacheConversation && i == len(req.Turns)-1 && len(blocks) > 0 {
			cacheBlock(blocks[len(blocks)-1])
		}
		switch t.Role {
		case RoleUser:
			out = append(out, anthropic.NewUserMessage(blocks...))
		case RoleAssistant:
			out = append(out, anthropic.NewAssistantMessage(blocks...))
		}
	}
	return out, docs
}

// Reference material is shared by everyone and questions arrive minutes apart, so it is cached for an hour:
// one write a morning instead of one after every five-minute lull. A cache read renews the hour for free.
var referenceCache = anthropic.CacheControlEphemeralParam{TTL: anthropic.CacheControlEphemeralTTLTTL1h}

// The breakpoint sits on the last stable block, so everything after it can vary per call.
func documentBlock(d Document, cache bool) anthropic.ContentBlockParamUnion {
	var source anthropic.DocumentBlockParamSourceUnion
	switch {
	case len(d.Pages) > 0:
		items := make([]anthropic.ContentBlockSourceContentItemUnionParam, len(d.Pages))
		for i, p := range d.Pages {
			items[i] = anthropic.ContentBlockSourceContentItemUnionParam{OfText: &anthropic.TextBlockParam{Text: p.Text}}
		}
		source.OfContent = &anthropic.ContentBlockSourceParam{
			Content: anthropic.ContentBlockSourceContentUnionParam{OfContentBlockSourceContent: items},
		}
	case len(d.PDF) > 0:
		source.OfBase64 = &anthropic.Base64PDFSourceParam{Data: base64.StdEncoding.EncodeToString(d.PDF)}
	default:
		source.OfText = &anthropic.PlainTextSourceParam{Data: d.Text}
	}
	b := anthropic.DocumentBlockParam{Source: source}
	if d.Title != "" {
		b.Title = anthropic.String(d.Title)
	}
	if d.Context != "" {
		b.Context = anthropic.String(d.Context)
	}
	if d.Cite {
		b.Citations = anthropic.CitationsConfigParam{Enabled: anthropic.Bool(true)}
	}
	if cache {
		b.CacheControl = referenceCache
	}
	return anthropic.ContentBlockParamUnion{OfDocument: &b}
}

func imageBlock(img Image) anthropic.ContentBlockParamUnion {
	return anthropic.ContentBlockParamUnion{OfImage: &anthropic.ImageBlockParam{
		Source: anthropic.ImageBlockParamSourceUnion{OfBase64: &anthropic.Base64ImageSourceParam{
			Data:      base64.StdEncoding.EncodeToString(img.Data),
			MediaType: imageTypes[img.MediaType],
		}},
	}}
}

func cacheBlock(b anthropic.ContentBlockParamUnion) {
	cc := anthropic.NewCacheControlEphemeralParam()
	switch {
	case b.OfText != nil:
		b.OfText.CacheControl = cc
	case b.OfDocument != nil:
		b.OfDocument.CacheControl = cc
	case b.OfImage != nil:
		b.OfImage.CacheControl = cc
	}
}
