package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMinio_RejectsOversize(t *testing.T) {
	objects := NewInMemoryObjectStore()
	data := make([]byte, maxCreativeBytes+1)
	_, _, err := UploadCreative(context.Background(), objects, "big.png", data)
	if !errors.Is(err, ErrOversizeImage) {
		t.Fatalf("error = %v, want ErrOversizeImage", err)
	}
}

func TestMinio_RejectsInvalidFormat(t *testing.T) {
	objects := NewInMemoryObjectStore()
	_, _, err := UploadCreative(context.Background(), objects, "a.gif", []byte("GIF89a"))
	if !errors.Is(err, ErrInvalidImageExt) {
		t.Fatalf("error = %v, want ErrInvalidImageExt", err)
	}
}

func TestMinio_StoresOnlyKeyAndHash(t *testing.T) {
	ctx := context.Background()
	objects := NewInMemoryObjectStore()
	data := []byte("\x89PNG\r\n\x1a\ncreative")
	key, hash, err := UploadCreative(ctx, objects, "素材.png", data)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if !strings.HasSuffix(key, ".png") {
		t.Fatalf("object key = %q, want .png suffix", key)
	}
	sum := sha256.Sum256(data)
	if hash != hex.EncodeToString(sum[:]) {
		t.Fatalf("sha256 = %q, want %q", hash, hex.EncodeToString(sum[:]))
	}
	stored := objects.(*memObjectStore).objects["creatives/"+key]
	if len(stored) != len(data) {
		t.Fatalf("stored bytes = %d, want %d", len(stored), len(data))
	}
}

func TestMinio_QualificationPresignWithin15Minutes(t *testing.T) {
	ctx := context.Background()
	objects := NewInMemoryObjectStore()
	url, err := PresignQualification(ctx, objects, "license.pdf", 14*time.Minute)
	if err != nil {
		t.Fatalf("presign: %v", err)
	}
	if !strings.Contains(url, "qualifications") {
		t.Fatalf("url = %q, want private bucket", url)
	}
	if _, err := PresignQualification(ctx, objects, "license.pdf", 16*time.Minute); !errors.Is(err, ErrPresignTooLong) {
		t.Fatalf("error = %v, want ErrPresignTooLong", err)
	}
}
