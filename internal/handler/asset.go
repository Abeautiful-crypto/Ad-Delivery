package handler

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
)

// 素材存储：按项目约束，数据库只存 object_key，不存二进制（001_init 表注释）。
// 本地演示用文件系统落盘，接口形态与 MinIO 一致，后续换 internal/store/object.go 即可。
const (
	maxAssetBytes = 5 << 20 // 5MB
	assetURLPath  = "/api/v1/open/assets/"
)

var assetKeyPattern = regexp.MustCompile(`^[a-f0-9]{16}\.(png|jpg|webp|gif)$`)

func assetDir() string {
	if v := strings.TrimSpace(os.Getenv("ASSET_DIR")); v != "" {
		return v
	}
	return filepath.Join("data", "uploads")
}

var assetExtByMime = map[string]string{
	"image/png":  "png",
	"image/jpeg": "jpg",
	"image/webp": "webp",
	"image/gif":  "gif",
}

// uploadAsset 接收 data URL（原型用 FileReader 生成的 base64），落盘后返回 object_key 与可访问 URL。
func (d Deps) uploadAsset(c *gin.Context) {
	var req struct {
		Data string `json:"data"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, CodeInvalidArgument, "invalid asset body")
		return
	}
	mime, payload, ok := parseDataURL(req.Data)
	if !ok {
		Fail(c, 400, CodeInvalidArgument, "data must be a base64 image data URL")
		return
	}
	ext, allowed := assetExtByMime[mime]
	if !allowed {
		Fail(c, 400, CodeInvalidArgument, "only png/jpeg/webp/gif are supported")
		return
	}
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		Fail(c, 400, CodeInvalidArgument, "invalid base64 payload")
		return
	}
	if len(raw) == 0 || len(raw) > maxAssetBytes {
		Fail(c, 400, CodeInvalidArgument, fmt.Sprintf("asset size must be 1B~%dMB", maxAssetBytes>>20))
		return
	}

	sum := sha256.Sum256(raw)
	key := hex.EncodeToString(sum[:8]) + "." + ext
	dir := assetDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		Fail(c, 500, CodeInternal, "create asset dir failed: "+err.Error())
		return
	}
	if err := os.WriteFile(filepath.Join(dir, key), raw, 0o644); err != nil {
		Fail(c, 500, CodeInternal, "write asset failed: "+err.Error())
		return
	}
	OK(c, gin.H{"object_key": key, "url": assetURLPath + key, "size": len(raw), "mime": mime})
}

// serveAsset 公开读取素材；key 严格校验，避免目录穿越。
func (d Deps) serveAsset(c *gin.Context) {
	key := c.Param("key")
	if !assetKeyPattern.MatchString(key) {
		c.Status(http.StatusNotFound)
		return
	}
	full := filepath.Join(assetDir(), key)
	if st, err := os.Stat(full); err != nil || st.IsDir() {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", "public, max-age=86400")
	c.File(full)
}

// parseDataURL 拆分 "data:image/png;base64,xxx"。
func parseDataURL(s string) (mime, payload string, ok bool) {
	const prefix = "data:"
	if !strings.HasPrefix(s, prefix) {
		return "", "", false
	}
	rest := s[len(prefix):]
	idx := strings.Index(rest, ";base64,")
	if idx <= 0 {
		return "", "", false
	}
	return rest[:idx], rest[idx+len(";base64,"):], true
}
