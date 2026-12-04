// Package mysqlstore 是 service 层 Store 接口的 MySQL 实现。
//
// 设计约束：
//   - 金额一律走 DECIMAL(18,4)，用 shopspring/decimal 读写，禁止 float（铁律 4）；
//   - 软删除列 deleted_at 由本层维护，查询一律带 deleted_at IS NULL；
//   - 所有写操作使用参数化 SQL，不拼字符串。
package mysqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

// Open 建立连接池并做一次真实探活；失败即返回错误，由调用方决定是否终止启动。
func Open(dsn string) (*sql.DB, error) {
	if dsn == "" {
		return nil, errors.New("mysql dsn is empty")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(30 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping mysql: %w", err)
	}
	return db, nil
}
