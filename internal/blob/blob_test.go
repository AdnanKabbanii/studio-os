package blob_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"

	"studioos/platform/internal/blob"
)

func stores(t *testing.T) map[string]blob.Store {
	t.Helper()
	dir, err := blob.NewDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dir.Close() })

	backend := s3mem.New()
	if err := backend.CreateBucket("documents"); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(gofakes3.New(backend).Server())
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	s3, err := blob.NewS3(blob.S3Config{
		Endpoint: u.Host, Region: "eu-central", Bucket: "documents",
		AccessKey: "test", SecretKey: "test-secret", Insecure: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s3.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	return map[string]blob.Store{"dir": dir, "s3": s3}
}

func TestStoreContract(t *testing.T) {
	ctx := context.Background()
	content := []byte("%PDF-1.7 brief — موجز")
	for name, store := range stores(t) {
		t.Run(name, func(t *testing.T) {
			key, err := blob.NewKey("documents")
			if err != nil {
				t.Fatal(err)
			}
			if err := store.Put(ctx, key, bytes.NewReader(content), int64(len(content)), "application/pdf"); err != nil {
				t.Fatal(err)
			}
			rc, err := store.Get(ctx, key)
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil || !bytes.Equal(got, content) {
				t.Errorf("read back %q, %v", got, err)
			}

			missing, err := blob.NewKey("documents")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.Get(ctx, missing); !errors.Is(err, blob.ErrNotFound) {
				t.Errorf("missing blob: %v", err)
			}
			for _, bad := range []string{"../etc/passwd", "/abs", "Documents/x", "a//b", "a/b/", ""} {
				if err := store.Put(ctx, bad, strings.NewReader("x"), 1, "text/plain"); err == nil {
					t.Errorf("key %q must be rejected", bad)
				}
			}
		})
	}
}

func TestDirRejectsShortWritesAndOverwrites(t *testing.T) {
	ctx := context.Background()
	dir, err := blob.NewDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dir.Close() })
	key, err := blob.NewKey("documents")
	if err != nil {
		t.Fatal(err)
	}
	if err := dir.Put(ctx, key, strings.NewReader("short"), 99, "text/plain"); err == nil {
		t.Error("a size mismatch must fail")
	}
	if _, err := dir.Get(ctx, key); !errors.Is(err, blob.ErrNotFound) {
		t.Errorf("a failed write must leave nothing behind: %v", err)
	}
	if err := dir.Put(ctx, key, strings.NewReader("one"), 3, "text/plain"); err != nil {
		t.Fatal(err)
	}
	if err := dir.Put(ctx, key, strings.NewReader("two"), 3, "text/plain"); err == nil {
		t.Error("blobs are written once")
	}
}
