package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// fakeClaude speaks enough of the Messages API for the platform: streamed chat answers at a realistic
// pace, valid structured output for the brief check, titles and token counts. Load runs never reach
// Anthropic and never cost anything.
func fakeClaude(args []string, logger *slog.Logger) error {
	fs := flag.NewFlagSet("fake-claude", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:9099", "listen address")
	tokens := fs.Int("tokens", 150, "text deltas per streamed chat answer")
	interval := fs.Duration("interval", 30*time.Millisecond, "time between deltas, so an answer streams for tokens × interval")
	briefDelay := fs.Duration("brief-delay", 3*time.Second, "how long a brief check takes to answer")
	if err := fs.Parse(args); err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/messages/count_tokens", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		writeJSON(w, map[string]any{"input_tokens": 120})
	})
	mux.HandleFunc("POST /v1/messages", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Stream       bool `json:"stream"`
			OutputConfig struct {
				Format struct {
					Schema json.RawMessage `json:"schema"`
				} `json:"format"`
			} `json:"output_config"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("request-id", "req_fake")
		switch {
		case !req.Stream:
			writeJSON(w, message("Load test chat"))
		case len(req.OutputConfig.Format.Schema) > 0:
			time.Sleep(*briefDelay)
			stream(w, r, []string{briefOutput(req.OutputConfig.Format.Schema)}, 0)
		default:
			deltas := make([]string, *tokens)
			for i := range deltas {
				deltas[i] = words[i%len(words)] + " "
			}
			stream(w, r, deltas, *interval)
		}
	})
	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	logger.Info("fake Claude listening", "addr", *addr, "stream", (time.Duration(*tokens) * *interval).String())
	return srv.ListenAndServe()
}

var words = strings.Fields("The brief needs the stand size, the hall and the budget before design can start, and the client should confirm who signs off")

func message(text string) map[string]any {
	return map[string]any{
		"id": "msg_fake", "type": "message", "role": "assistant", "model": "claude-sonnet-5-5",
		"content":     []map[string]any{{"type": "text", "text": text}},
		"stop_reason": "end_turn", "stop_sequence": nil, "stop_details": nil,
		"usage": map[string]any{"input_tokens": 300, "output_tokens": 8, "cache_creation_input_tokens": 0, "cache_read_input_tokens": 0},
	}
}

// briefOutput answers every field the schema allows as missing, which the platform accepts as valid.
func briefOutput(schema json.RawMessage) string {
	var s struct {
		Properties struct {
			Fields struct {
				Items struct {
					Properties struct {
						Key struct {
							Enum []string `json:"enum"`
						} `json:"key"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"fields"`
		} `json:"properties"`
	}
	_ = json.Unmarshal(schema, &s)
	var fields []map[string]any
	for _, k := range s.Properties.Fields.Items.Properties.Key.Enum {
		fields = append(fields, map[string]any{"key": k, "status": "missing", "value": "", "evidence": []any{}, "note": "", "question_en": "", "question_ar": ""})
	}
	raw, _ := json.Marshal(map[string]any{"fields": fields})
	return string(raw)
}

func stream(w http.ResponseWriter, r *http.Request, deltas []string, interval time.Duration) {
	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	send := func(event string, data any) bool {
		raw, _ := json.Marshal(data)
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, raw); err != nil {
			return false
		}
		if flusher != nil {
			flusher.Flush()
		}
		return true
	}
	start := message("")
	start["content"] = []any{}
	start["stop_reason"] = nil
	start["usage"] = map[string]any{"input_tokens": 2400, "output_tokens": 1, "cache_creation_input_tokens": 0, "cache_read_input_tokens": 2000}
	send("message_start", map[string]any{"type": "message_start", "message": start})
	send("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "text", "text": ""}})
	for _, d := range deltas {
		if interval > 0 {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(interval):
			}
		}
		if !send("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": d}}) {
			return
		}
	}
	send("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
	send("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": "end_turn", "stop_sequence": nil, "stop_details": nil}, "usage": map[string]any{"output_tokens": len(deltas) + 1}})
	send("message_stop", map[string]any{"type": "message_stop"})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
