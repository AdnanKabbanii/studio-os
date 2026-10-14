package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

type exchange struct {
	msg       *anthropic.Message
	requestID string
	err       error
	streamed  bool
}

// endedEarly is a stream that started but never got its final message_delta, which carries the
// stop reason and the real output token count.
func (ex exchange) endedEarly() bool {
	return ex.streamed && ex.msg != nil && ex.msg.ID != "" && ex.msg.StopReason == ""
}

type outcome struct {
	result  Result
	stop    string
	refusal string
	code    ErrorCode
	err     error
}

func (c *Client) send(ctx context.Context, params anthropic.MessageNewParams) exchange {
	var raw *http.Response
	msg, err := c.api.Messages.New(ctx, params, option.WithResponseInto(&raw))
	return exchange{msg: msg, requestID: requestID(raw), err: err}
}

func (c *Client) stream(ctx context.Context, params anthropic.MessageNewParams, onText func(string) error) exchange {
	var raw *http.Response
	s := c.api.Messages.NewStreaming(ctx, params, option.WithResponseInto(&raw))
	defer func() { _ = s.Close() }()
	msg := &anthropic.Message{}
	for s.Next() {
		event := s.Current()
		if err := msg.Accumulate(event); err != nil {
			return exchange{msg: msg, requestID: requestID(raw), err: fmt.Errorf("read stream: %w", err), streamed: true}
		}
		// The union's own fields, not AsAny: AsAny decodes the event's JSON again, and on a long answer that
		// was most of what streaming allocated.
		if event.Type == "content_block_delta" && event.Delta.Type == "text_delta" {
			if err := onText(event.Delta.Text); err != nil {
				return exchange{msg: msg, requestID: requestID(raw), err: fmt.Errorf("deliver text: %w: %w", context.Canceled, err), streamed: true}
			}
		}
	}
	return exchange{msg: msg, requestID: requestID(raw), err: s.Err(), streamed: true}
}

// countPartialOutput replaces the placeholder output count of a stream that ended early with the
// token count of the text that arrived, using the free token-counting endpoint. The count includes a
// few tokens of message framing and misses unseen thinking, so the row is marked as an estimate.
func (c *Client) countPartialOutput(ctx context.Context, model string, o *outcome) {
	o.result.Usage.Estimated = true
	if strings.TrimSpace(o.result.Text) == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), countTimeout)
	defer cancel()
	n, err := c.api.Messages.CountTokens(ctx, anthropic.MessageCountTokensParams{
		Model:    model,
		Messages: []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(o.result.Text))},
	})
	if err != nil {
		c.logger.WarnContext(ctx, "count tokens of a stream that ended early", "error", err)
		return
	}
	o.result.Usage.OutputTokens = max(o.result.Usage.OutputTokens, n.InputTokens)
	if cost, err := Cost(model, o.result.Usage); err == nil {
		o.result.CostUSD = cost
	}
}

func requestID(r *http.Response) string {
	if r == nil {
		return ""
	}
	return r.Header.Get("request-id")
}

// evaluate keeps whatever text arrived even when the call failed, so a stopped chat answer can be saved.
func evaluate(ex exchange, route Route, model string, docs []Document) outcome {
	o := outcome{result: Result{Model: model, RequestID: ex.requestID}}
	if ex.msg != nil {
		o.result.Usage = usageFrom(ex.msg.Usage)
		o.result.Segments = segments(ex.msg, docs)
		o.result.Text = joinSegments(o.result.Segments)
	}
	if cost, err := Cost(model, o.result.Usage); err == nil {
		o.result.CostUSD = cost
	}
	if ex.err != nil {
		e := classify(ex.err, ex.requestID)
		o.code, o.err, o.result.RequestID = e.Code, e, e.RequestID
		return o
	}
	msg := ex.msg
	if msg == nil || msg.StopReason == "" {
		o.code = CodeIncomplete
		o.err = &Error{Code: CodeIncomplete, RequestID: ex.requestID, err: fmt.Errorf("response ended without a stop reason")}
		return o
	}
	o.stop = string(msg.StopReason)
	o.result.StopReason = o.stop
	o.err = stopError(msg)
	var refusal *RefusalError
	if errors.As(o.err, &refusal) {
		o.refusal = refusal.Category
	}
	if o.err == nil && route.Schema != nil && !json.Valid([]byte(o.result.Text)) {
		o.err = ErrInvalidOutput
	}
	return o
}

func stopError(msg *anthropic.Message) error {
	switch msg.StopReason {
	case anthropic.StopReasonEndTurn, anthropic.StopReasonStopSequence:
		return nil
	case anthropic.StopReasonRefusal:
		return &RefusalError{Category: string(msg.StopDetails.Category), Explanation: msg.StopDetails.Explanation}
	case anthropic.StopReasonMaxTokens, anthropic.StopReasonModelContextWindowExceeded:
		return ErrTruncated
	// Both need tools; no route sends tools yet. Handle them here when the first one does.
	case anthropic.StopReasonToolUse, anthropic.StopReasonPauseTurn:
		return fmt.Errorf("%w: %s", ErrUnexpectedStop, msg.StopReason)
	}
	return fmt.Errorf("%w: %q", ErrUnexpectedStop, msg.StopReason)
}

func joinSegments(segs []Segment) string {
	var b strings.Builder
	for _, seg := range segs {
		b.WriteString(seg.Text)
	}
	return b.String()
}

// segments returns the answer's text blocks in order, each with the sources it cites.
func segments(msg *anthropic.Message, docs []Document) []Segment {
	var out []Segment
	for _, block := range msg.Content {
		// The union's fields, not AsAny: a stream cut off mid-block only updates the fields.
		if block.Type != "text" {
			continue
		}
		seg := Segment{Text: block.Text}
		for _, c := range block.Citations {
			if cit, ok := citation(c, docs); ok {
				seg.Citations = append(seg.Citations, cit)
			}
		}
		out = append(out, seg)
	}
	return out
}

// citation maps the API's location to the cited document's own page numbers.
// Page and block end indexes from the API are exclusive.
func citation(c anthropic.TextCitationUnion, docs []Document) (Citation, bool) {
	if c.DocumentIndex < 0 || int(c.DocumentIndex) >= len(docs) {
		return Citation{}, false
	}
	d := docs[c.DocumentIndex]
	out := Citation{Ref: d.Ref, Title: d.Title, CitedText: c.CitedText}
	switch c.Type {
	case "page_location":
		out.StartPage, out.EndPage = c.StartPageNumber, max(c.StartPageNumber, c.EndPageNumber-1)
	case "content_block_location":
		start, end := int(c.StartBlockIndex), int(c.EndBlockIndex)-1
		if start >= 0 && start < len(d.Pages) {
			out.StartPage = d.Pages[start].Number
			out.EndPage = out.StartPage
		}
		if end >= start && end < len(d.Pages) {
			out.EndPage = d.Pages[end].Number
		}
	}
	return out, true
}

func usageFrom(u anthropic.Usage) Usage {
	write5m, write1h := u.CacheCreation.Ephemeral5mInputTokens, u.CacheCreation.Ephemeral1hInputTokens
	if rest := u.CacheCreationInputTokens - write5m - write1h; rest > 0 {
		write5m += rest
	}
	return Usage{
		InputTokens:        u.InputTokens,
		OutputTokens:       u.OutputTokens,
		CacheWrite5mTokens: write5m,
		CacheWrite1hTokens: write1h,
		ThinkingTokens:     u.OutputTokensDetails.ThinkingTokens,
		CacheReadTokens:    u.CacheReadInputTokens,
		InferenceGeo:       u.InferenceGeo,
		ServiceTier:        string(u.ServiceTier),
	}
}
