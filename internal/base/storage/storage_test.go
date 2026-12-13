package storage

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func newTestLocalStorage(t *testing.T) *LocalStorage {
	t.Helper()
	rootDir := t.TempDir()
	conf := viper.New()
	conf.Set("storage.local.dir", rootDir)
	conf.Set("storage.local.url_prefix", "/imgs")
	store, err := NewLocalStorage(conf)
	if err != nil {
		t.Fatalf("NewLocalStorage failed: %v", err)
	}
	return store
}

func TestLocalStoragePutAndDelete(t *testing.T) {
	store := newTestLocalStorage(t)
	ctx := context.Background()

	fileURL, err := store.PutObject(ctx, "blogs/2026/12/10/abc.png", strings.NewReader("hello"), "image/png")
	if err != nil {
		t.Fatalf("PutObject failed: %v", err)
	}
	if fileURL != "/imgs/blogs/2026/12/10/abc.png" {
		t.Fatalf("unexpected url: %s", fileURL)
	}
	target := filepath.Join(store.rootDir, filepath.FromSlash("blogs/2026/12/10/abc.png"))
	if _, statErr := os.Stat(target); statErr != nil {
		t.Fatalf("uploaded file missing: %v", statErr)
	}

	if err := store.DeleteObject(ctx, fileURL); err != nil {
		t.Fatalf("DeleteObject by url failed: %v", err)
	}
	if _, statErr := os.Stat(target); !os.IsNotExist(statErr) {
		t.Fatalf("file should be removed, statErr=%v", statErr)
	}

	// 幂等：文件已不存在时再次删除不报错
	if err := store.DeleteObject(ctx, fileURL); err != nil {
		t.Fatalf("DeleteObject should be idempotent, got %v", err)
	}
}

func TestLocalStorageRejectsTraversal(t *testing.T) {
	store := newTestLocalStorage(t)
	ctx := context.Background()

	cases := []string{
		"/imgs/../etc/passwd",
		"/imgs/blogs/../../secret.txt",
		"../config/local.yml",
	}
	for _, ref := range cases {
		if err := store.DeleteObject(ctx, ref); err == nil {
			t.Fatalf("expected error for malicious ref %q", ref)
		}
	}
	if _, err := store.PutObject(ctx, "../evil.png", strings.NewReader("x"), "image/png"); err == nil {
		t.Fatal("expected PutObject to reject traversal object key")
	}
}

func TestLocalStorageOnlyDeletesBlogsPrefix(t *testing.T) {
	store := newTestLocalStorage(t)
	ctx := context.Background()
	// icons/ 目录不允许通过删除接口操作
	if err := store.DeleteObject(ctx, "/imgs/icons/default-icon.png"); err == nil {
		t.Fatal("expected error when deleting non-blogs object")
	}
}

func TestExtractObjectKey(t *testing.T) {
	cases := map[string]string{
		"https://cdn.example.com/life-mall/blogs/2026/12/10/a.png": "life-mall/blogs/2026/12/10/a.png",
		"/imgs/blogs/2026/12/10/a.png":                             "blogs/2026/12/10/a.png",
		"blogs/2026/12/10/a.png":                                   "blogs/2026/12/10/a.png",
	}
	for ref, want := range cases {
		got, err := extractObjectKey(ref, "/imgs")
		if err != nil {
			t.Fatalf("extractObjectKey(%q) error: %v", ref, err)
		}
		if got != want {
			t.Fatalf("extractObjectKey(%q) = %q, want %q", ref, got, want)
		}
	}
}
