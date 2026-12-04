package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	ErrOversizeImage   = errors.New("image exceeds 2MB")
	ErrInvalidImageExt = errors.New("image format not allowed")
	ErrPresignTooLong  = errors.New("presigned url ttl must be <= 15 minutes")
)

const maxCreativeBytes = 2 * 1024 * 1024

// ObjectStore 抽象 MinIO：单测用内存实现，生产接 MinIO SDK。
type ObjectStore interface {
	Put(ctx context.Context, bucket, key string, data []byte) error
	Presign(ctx context.Context, bucket, key string, ttl time.Duration) (string, error)
}

type memObjectStore struct {
	mu      sync.Mutex
	objects map[string][]byte
}

func NewInMemoryObjectStore() ObjectStore {
	return &memObjectStore{objects: map[string][]byte{}}
}

func (m *memObjectStore) Put(ctx context.Context, bucket, key string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects[bucket+"/"+key] = append([]byte(nil), data...)
	return nil
}

func (m *memObjectStore) Presign(ctx context.Context, bucket, key string, ttl time.Duration) (string, error) {
	return fmt.Sprintf("https://%s.local/%s?expires=%d", bucket, key, int64(ttl/time.Second)), nil
}

func randomObjectID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("fallback%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// UploadCreative 校验格式与大小，DB 侧只应保存返回的 objectKey 与 sha256。
func UploadCreative(ctx context.Context, objects ObjectStore, filename string, data []byte) (string, string, error) {
	if len(data) > maxCreativeBytes {
		return "", "", ErrOversizeImage
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))
	switch ext {
	case "jpg", "png", "webp":
	default:
		return "", "", ErrInvalidImageExt
	}
	sum := sha256.Sum256(data)
	key := randomObjectID() + "." + ext
	if err := objects.Put(ctx, "creatives", key, data); err != nil {
		return "", "", err
	}
	return key, hex.EncodeToString(sum[:]), nil
}

// PresignQualification 资质材料走私有桶，预签名 URL 有效期不得超过 15 分钟。
func PresignQualification(ctx context.Context, objects ObjectStore, key string, ttl time.Duration) (string, error) {
	if ttl <= 0 || ttl > 15*time.Minute {
		return "", ErrPresignTooLong
	}
	return objects.Presign(ctx, "qualifications", key, ttl)
}
