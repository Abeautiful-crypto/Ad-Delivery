package handler

import (
	"github.com/gin-gonic/gin"
)

// Recovery 捕获 panic 并返回 500 INTERNAL，不向前端泄露堆栈或内部细节。
func Recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				if !c.Writer.Written() {
					Fail(c, 500, CodeInternal, "internal server error")
				}
			}
		}()
		c.Next()
	}
}
