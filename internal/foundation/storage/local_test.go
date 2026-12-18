package storage

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestLocalStorageRoundTripAndTraversal(t *testing.T) {
	s := NewLocal(t.TempDir())
	ctx := context.Background()
	if _, err := s.Upload(ctx, "hr/abc/ktp.pdf", []byte("hello"), "application/pdf"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Download(ctx, "hr/abc/ktp.pdf")
	if err != nil || string(got) != "hello" {
		t.Fatalf("got %q %v", got, err)
	}
	if err := s.Delete(ctx, "hr/abc/ktp.pdf"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Download(ctx, "hr/abc/ktp.pdf"); err == nil {
		t.Fatal("deleted file must be gone")
	}
	if err := s.Delete(ctx, "hr/abc/ktp.pdf"); err != nil {
		t.Fatal("deleting twice is not an error")
	}
	for _, bad := range []string{"../escape", "/etc/passwd", "a/../../b", ""} {
		if _, err := s.Upload(ctx, bad, []byte("x"), ""); err == nil {
			t.Errorf("key %q must be refused", bad)
		}
	}
}

func TestLocalStreamStorageRoundTrip(t *testing.T) {
	ss := NewLocalStream(t.TempDir())
	ctx := context.Background()
	payload := "CREATE TABLE test (id int);\n"
	key := "backups/tenants/cmp_1/2026/12/test.sql.gz"
	if ss.ProviderName() != "local" {
		t.Fatalf("expected local provider, got %q", ss.ProviderName())
	}
	if _, err := ss.UploadStream(ctx, key, strings.NewReader(payload), int64(len(payload)), "application/gzip"); err != nil {
		t.Fatal(err)
	}
	rc, size, err := ss.DownloadStream(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	if size != int64(len(payload)) {
		t.Fatalf("expected size %d, got %d", len(payload), size)
	}
	raw, err := io.ReadAll(rc)
	if err != nil || string(raw) != payload {
		t.Fatalf("got %q %v", raw, err)
	}
}
