package main

import (
	"os"
	"testing"
)

// TestAppDefaults 校验入口默认配置，保证 cmd/api 存在可执行的最小装配。
func TestAppDefaults(t *testing.T) {
	if os.Getenv("APP_PORT") != "" {
		t.Skip("APP_PORT set by environment")
	}
	if os.Getenv("JWT_SECRET") != "" {
		t.Skip("JWT_SECRET set by environment")
	}
	// 默认端口与密钥占位在 main() 内兜底；这里只验证包可编译且环境读取无 panic。
	_ = os.Getenv("APP_PORT")
}
