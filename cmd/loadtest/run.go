package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

type client struct {
	base string
	http *http.Client
}

func newClient(base string, conns int) *client {
	return &client{base: base, http: &http.Client{
		Timeout:   2 * time.Minute,
		Transport: &http.Transport{MaxIdleConns: conns * 2, MaxIdleConnsPerHost: conns * 2, IdleConnTimeout: 90 * time.Second},
	}}
}

// do sends one request as user and returns the status and body; a non-2xx status is not an error here.
func (c *client) do(ctx context.Context, user, method, path string, body any) (int, []byte, error) {
	var r io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		r = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, r)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if user != "" {
		req.Header.Set("X-Dev-User", user)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	out, err := io.ReadAll(resp.Body)
	return resp.StatusCode, out, err
}

// stream posts a reply request and reads the server-sent events to the end, timing the first text.
func (c *client) stream(ctx context.Context, user, path string) (status int, first time.Duration, err error) {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("X-Dev-User", user)
	req.Header.Set("Accept", "text/event-stream")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return resp.StatusCode, 0, nil
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for sc.Scan() {
		line := sc.Text()
		if first == 0 && line == "event: delta" {
			first = time.Since(start)
		}
		if line == "event: error" {
			return 599, first, nil
		}
		if line == "event: done" {
			return http.StatusOK, first, nil
		}
	}
	if err := sc.Err(); err != nil {
		return 0, first, err
	}
	return 598, first, nil
}

func run(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	base := fs.String("base", "http://127.0.0.1:8082", "server under test")
	debug := fs.String("debug", "http://127.0.0.1:6061", "the server's DEBUG_ADDR, for memory and goroutine samples")
	scenario := fs.String("scenario", "reads", "reads | usage | chat | brief | mixed")
	conc := fs.Int("c", 50, "concurrent virtual users")
	dur := fs.Duration("d", 30*time.Second, "how long to run")
	users := fs.Int("users", 300, "seeded people to spread the load across")
	briefs := fs.Int("briefs", 100, "brief checks to queue (brief scenario)")
	path := fs.String("path", "/up", "the URL path for the get and sse scenarios, which load any server, not only this one")
	if err := fs.Parse(args); err != nil {
		return err
	}
	c := newClient(*base, *conc+16)
	rec := newRecorder()
	ctx, cancel := context.WithTimeout(ctx, *dur)
	defer cancel()
	mem := sampleMemory(ctx, c, *debug)

	start := time.Now()
	var err error
	switch *scenario {
	case "reads":
		err = reads(ctx, c, rec, *conc, *users)
	case "usage":
		err = usage(ctx, c, rec, *conc)
	case "chat":
		err = chat(ctx, c, rec, *conc, *users)
	case "brief":
		err = briefLoad(context.WithoutCancel(ctx), c, rec, *briefs, *users)
	case "get":
		err = getLoop(ctx, c, rec, *conc, *path)
	case "sse":
		err = sseLoop(ctx, c, rec, *conc, *path)
	case "mixed":
		var wg sync.WaitGroup
		errs := make([]error, 2)
		wg.Go(func() { errs[0] = chat(ctx, c, rec, *conc, *users) })
		wg.Go(func() { errs[1] = reads(ctx, c, rec, max(*conc/10, 5), *users) })
		wg.Wait()
		err = errors.Join(errs...)
	default:
		return fmt.Errorf("unknown scenario %q", *scenario)
	}
	if err != nil {
		return err
	}
	elapsed := time.Since(start)
	cancel()
	return rec.report(os.Stdout, *scenario, *conc, elapsed, <-mem)
}

func user(i, users int) string { return userEmail(i % users) }

func readJSON(raw []byte, v any) error {
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("read response: %w (%.200s)", err, raw)
	}
	return nil
}

// reads mixes the requests people make while working, weighted by how often the UI makes them.
func reads(ctx context.Context, c *client, rec *recorder, conc, users int) error {
	var projects struct {
		Items []struct {
			Code string `json:"code"`
		} `json:"items"`
	}
	_, raw, err := c.do(ctx, user(0, users), http.MethodGet, "/api/projects?limit=200", nil)
	if err != nil {
		return err
	}
	if err := readJSON(raw, &projects); err != nil || len(projects.Items) == 0 {
		return fmt.Errorf("no projects to read: %w", err)
	}
	chats := make([][]string, conc)
	for w := range conc {
		var list struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		_, raw, err := c.do(ctx, user(w, users), http.MethodGet, "/api/conversations", nil)
		if err != nil {
			return err
		}
		if err := readJSON(raw, &list); err != nil {
			return err
		}
		for _, it := range list.Items {
			chats[w] = append(chats[w], it.ID)
		}
	}
	type req struct{ name, path string }
	var wg sync.WaitGroup
	for w := range conc {
		wg.Go(func() {
			u := user(w, users)
			for i := 0; ctx.Err() == nil; i++ {
				p := projects.Items[(w*31+i)%len(projects.Items)].Code
				mix := []req{
					{"projects list", "/api/projects"},
					{"chat list", "/api/conversations"},
					{"project", "/api/projects/" + p},
					{"project documents", "/api/projects/" + p + "/documents"},
					{"me", "/api/me"},
					{"chat search (titles)", "/api/conversations?q=stand"},
					{"chat search (message text)", "/api/conversations?q=item%20" + fmt.Sprint(i%40)},
				}
				if len(chats[w]) > 0 {
					id := chats[w][i%len(chats[w])]
					mix = append(mix, req{"chat with 24 messages", "/api/conversations/" + id}, req{"chat with 24 messages", "/api/conversations/" + id})
				}
				r := mix[i%len(mix)]
				t := time.Now()
				status, _, err := c.do(ctx, u, http.MethodGet, r.path, nil)
				rec.add(r.name, time.Since(t), 0, status, err, ctx)
			}
		})
	}
	wg.Wait()
	return nil
}

// usage is the heaviest read: the admin's Usage page over six months of Claude calls.
func usage(ctx context.Context, c *client, rec *recorder, conc int) error {
	from := time.Now().AddDate(0, -6, 0).Format(time.DateOnly)
	to := time.Now().Format(time.DateOnly)
	var wg sync.WaitGroup
	for range conc {
		wg.Go(func() {
			for ctx.Err() == nil {
				t := time.Now()
				status, _, err := c.do(ctx, userEmail(0), http.MethodGet, "/api/usage?from="+from+"&to="+to, nil)
				rec.add("usage, 6 months, all people", time.Since(t), 0, status, err, ctx)
			}
		})
	}
	wg.Wait()
	return nil
}

// chat has every virtual user ask a question and read the streamed answer, then ask a follow-up in the
// same chat, as fast as the per-person limit allows (one message every 4 seconds after a burst).
func chat(ctx context.Context, c *client, rec *recorder, conc, users int) error {
	if conc > users {
		return fmt.Errorf("chat needs one seeded person per virtual user: -c %d > -users %d", conc, users)
	}
	var wg sync.WaitGroup
	for w := range conc {
		wg.Go(func() {
			// People arrive over a couple of seconds, not in one instant; an instant burst of hundreds of new
			// connections overflows the operating system's accept queue before the server sees them.
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(w) * 4 * time.Millisecond):
			}
			u := user(w, users)
			conv := ""
			for i := 0; ctx.Err() == nil; i++ {
				began := time.Now()
				body := map[string]any{"content": fmt.Sprintf("What does the procedure say about storage on stand %d? (question %d)", w, i)}
				if conv != "" {
					body["conversation_id"] = conv
				}
				status, raw, err := c.do(ctx, u, http.MethodPost, "/api/chat/messages", body)
				rec.add("send message", time.Since(began), 0, status, err, ctx)
				if err != nil || status != http.StatusCreated {
					return
				}
				var sent struct {
					Conversation struct {
						ID string `json:"id"`
					} `json:"conversation"`
				}
				if readJSON(raw, &sent) != nil {
					return
				}
				conv = sent.Conversation.ID
				t := time.Now()
				status, first, err := c.stream(ctx, u, "/api/conversations/"+conv+"/reply")
				rec.add("streamed answer", time.Since(t), first, status, err, ctx)
				if wait := 4*time.Second - time.Since(began); wait > 0 {
					select {
					case <-ctx.Done():
					case <-time.After(wait):
					}
				}
			}
		})
	}
	wg.Wait()
	return nil
}

// briefLoad queues brief checks on many projects at once and times each from request to result,
// which measures the job queue and its workers rather than the web server.
func briefLoad(ctx context.Context, c *client, rec *recorder, n, users int) error {
	text := "SYNTHETIC LOAD BRIEF. We need a 9 x 6 m space-only stand at a trade show in March. Budget around EUR 80,000."
	status, raw, err := c.do(ctx, user(0, users), http.MethodGet, "/api/brief-templates", nil)
	var templates struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err != nil || status != http.StatusOK || readJSON(raw, &templates) != nil || len(templates.Items) == 0 {
		return fmt.Errorf("no brief template to check against; seed the database first (status %d): %w", status, err)
	}
	templateID := templates.Items[0].ID
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			u := user(i, users)
			code := fmt.Sprintf("LOAD-2024-%04d", i+1)
			t := time.Now()
			status, raw, err := c.do(ctx, u, http.MethodPost, "/api/projects/"+code+"/brief-checks", map[string]any{"template_id": templateID, "text": text})
			rec.add("queue a brief check", time.Since(t), 0, status, err, ctx)
			var check struct {
				ID string `json:"id"`
			}
			if err != nil || status != http.StatusAccepted || readJSON(raw, &check) != nil {
				return
			}
			for {
				time.Sleep(250 * time.Millisecond)
				status, raw, err := c.do(ctx, u, http.MethodGet, "/api/brief-checks/"+check.ID, nil)
				var got struct {
					Status string `json:"status"`
				}
				if err != nil || status != http.StatusOK || readJSON(raw, &got) != nil {
					rec.add("brief check, request to result", time.Since(t), 0, status, err, ctx)
					return
				}
				if got.Status == "completed" || got.Status == "failed" {
					code := http.StatusOK
					if got.Status == "failed" {
						code = 597
					}
					rec.add("brief check, request to result", time.Since(t), 0, code, nil, ctx)
					return
				}
			}
		})
	}
	wg.Wait()
	return nil
}

type dbStats struct {
	Acquires      int64 `json:"acquires"`
	EmptyAcquires int64 `json:"empty_acquires"`
	WaitMs        int64 `json:"acquire_wait_ms"`
	MaxConns      int32 `json:"max_conns"`
}

// getLoop requests one path as fast as conc workers can, for comparing servers on equal terms.
func getLoop(ctx context.Context, c *client, rec *recorder, conc int, path string) error {
	var wg sync.WaitGroup
	for range conc {
		wg.Go(func() {
			for ctx.Err() == nil {
				t := time.Now()
				status, _, err := c.do(ctx, "", http.MethodGet, path, nil)
				rec.add("GET "+path, time.Since(t), 0, status, err, ctx)
			}
		})
	}
	wg.Wait()
	return nil
}

// sseLoop keeps conc server-sent event streams open, reading each to its done event and starting another.
func sseLoop(ctx context.Context, c *client, rec *recorder, conc int, path string) error {
	var wg sync.WaitGroup
	for w := range conc {
		wg.Go(func() {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(w) * 4 * time.Millisecond):
			}
			for ctx.Err() == nil {
				t := time.Now()
				status, first, err := c.get(ctx, path)
				rec.add("stream "+path, time.Since(t), first, status, err, ctx)
			}
		})
	}
	wg.Wait()
	return nil
}

func (c *client) get(ctx context.Context, path string) (int, time.Duration, error) {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return 0, 0, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	var first time.Duration
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if first == 0 && sc.Text() == "event: delta" {
			first = time.Since(start)
		}
		if sc.Text() == "event: done" {
			return resp.StatusCode, first, nil
		}
	}
	return 598, first, sc.Err()
}

type memSample struct {
	PeakHeapMB, PeakSysMB float64
	PeakGoroutines        int
	GCs                   uint32
	GCPauseMs             float64
	Samples               int
	DB                    dbStats
}

// sampleMemory polls the server's runtime statistics until ctx ends, keeping the peaks.
func sampleMemory(ctx context.Context, c *client, debug string) <-chan memSample {
	out := make(chan memSample, 1)
	go func() {
		var m memSample
		var first struct{ NumGC uint32 }
		var firstPause uint64
		var firstDB dbStats
		for i := 0; ; i++ {
			req, err := http.NewRequestWithContext(context.WithoutCancel(ctx), http.MethodGet, debug+"/debug/vars", nil)
			if err == nil {
				if resp, err := c.http.Do(req); err == nil {
					var v struct {
						DB         dbStats `json:"db"`
						Goroutines int     `json:"goroutines"`
						Memstats   struct {
							HeapInuse, Sys, PauseTotalNs uint64
							NumGC                        uint32
						} `json:"memstats"`
					}
					if json.NewDecoder(resp.Body).Decode(&v) == nil {
						if i == 0 {
							first.NumGC, firstPause, firstDB = v.Memstats.NumGC, v.Memstats.PauseTotalNs, v.DB
						}
						m.DB = dbStats{
							Acquires: v.DB.Acquires - firstDB.Acquires, EmptyAcquires: v.DB.EmptyAcquires - firstDB.EmptyAcquires,
							WaitMs: v.DB.WaitMs - firstDB.WaitMs, MaxConns: v.DB.MaxConns,
						}
						m.Samples++
						m.PeakHeapMB = max(m.PeakHeapMB, float64(v.Memstats.HeapInuse)/(1<<20))
						m.PeakSysMB = max(m.PeakSysMB, float64(v.Memstats.Sys)/(1<<20))
						m.PeakGoroutines = max(m.PeakGoroutines, v.Goroutines)
						m.GCs = v.Memstats.NumGC - first.NumGC
						m.GCPauseMs = float64(v.Memstats.PauseTotalNs-firstPause) / 1e6
					}
					_ = resp.Body.Close()
				}
			}
			select {
			case <-ctx.Done():
				out <- m
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
	}()
	return out
}

type series struct {
	durs    []time.Duration
	firsts  []time.Duration
	errs    map[string]int
	samples []string
}

type recorder struct {
	mu    sync.Mutex
	byOp  map[string]*series
	order []string
}

func newRecorder() *recorder { return &recorder{byOp: map[string]*series{}} }

// add records one request; requests cut off by the end of the run are not counted.
func (r *recorder) add(name string, d, first time.Duration, status int, err error, ctx context.Context) {
	if ctx.Err() != nil && (err != nil || status == 0) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.byOp[name]
	if !ok {
		s = &series{errs: map[string]int{}}
		r.byOp[name] = s
		r.order = append(r.order, name)
	}
	switch {
	case err != nil:
		s.errs["network"]++
		if msg := err.Error(); len(s.samples) < 3 && !slices.Contains(s.samples, msg) {
			s.samples = append(s.samples, msg)
		}
	case status >= 400:
		s.errs[fmt.Sprint(status)]++
	default:
		s.durs = append(s.durs, d)
		if first > 0 {
			s.firsts = append(s.firsts, first)
		}
	}
}

func pct(ds []time.Duration, p float64) time.Duration {
	if len(ds) == 0 {
		return 0
	}
	return ds[min(len(ds)-1, int(float64(len(ds))*p))]
}

func ms(d time.Duration) string { return fmt.Sprintf("%.1f", float64(d.Microseconds())/1000) }

func (r *recorder) report(w io.Writer, scenario string, conc int, elapsed time.Duration, m memSample) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []byte
	out = fmt.Appendf(out, "\n## %s · %d concurrent · %s\n\n", scenario, conc, elapsed.Round(time.Second))
	out = fmt.Appendln(out, "| Operation | OK | Errors | Per second | p50 ms | p90 ms | p99 ms | Max ms | First text p50 / p99 ms |")
	out = fmt.Appendln(out, "|---|---:|---|---:|---:|---:|---:|---:|---|")
	for _, name := range r.order {
		s, ok := r.byOp[name]
		if !ok {
			continue
		}
		slices.Sort(s.durs)
		slices.Sort(s.firsts)
		var errs []string
		for k, v := range s.errs {
			errs = append(errs, fmt.Sprintf("%s×%d", k, v))
		}
		slices.Sort(errs)
		first := ""
		if len(s.firsts) > 0 {
			first = ms(pct(s.firsts, 0.5)) + " / " + ms(pct(s.firsts, 0.99))
		}
		out = fmt.Appendf(out, "| %s | %d | %s | %.1f | %s | %s | %s | %s | %s |\n", name, len(s.durs), strings.Join(errs, " "),
			float64(len(s.durs))/elapsed.Seconds(), ms(pct(s.durs, 0.5)), ms(pct(s.durs, 0.9)), ms(pct(s.durs, 0.99)),
			ms(pct(s.durs, 1)), first)
	}
	for _, name := range r.order {
		s, ok := r.byOp[name]
		if !ok {
			continue
		}
		for _, msg := range s.samples {
			out = fmt.Appendf(out, "\n- %s error: %s", name, msg)
		}
	}
	if m.Samples > 0 {
		out = fmt.Appendf(out, "\nServer: peak heap %.0f MB, peak memory from the OS %.0f MB, peak goroutines %d, %d GCs pausing %.1f ms in total.\n",
			m.PeakHeapMB, m.PeakSysMB, m.PeakGoroutines, m.GCs, m.GCPauseMs)
		if m.DB.Acquires > 0 {
			out = fmt.Appendf(out, "Database pool (%d connections): %d acquires, %.1f%% had to wait for a connection, %.1f ms average wait among those.\n",
				m.DB.MaxConns, m.DB.Acquires, float64(m.DB.EmptyAcquires)*100/float64(m.DB.Acquires),
				float64(m.DB.WaitMs)/float64(max(m.DB.EmptyAcquires, 1)))
		}
	}
	_, err := w.Write(out)
	return err
}
