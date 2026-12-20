// Package store 负责所有 MySQL 读写。业务规则和 HTTP 语义留在 httpapi，
// 这样后续加入任务、审核、Agent 运行时可以复用同一套数据访问层。
package store

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/go-sql-driver/mysql"
)

var (
	ErrNotFound = errors.New("store: not found")
	ErrConflict = errors.New("store: conflict")
)

type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

type scanner interface {
	Scan(dest ...any) error
}

// normalizeError 把驱动错误收敛为调用方需要区分的少量哨兵错误。
// 其余错误保持原样交给上层记录并返回 500。
func normalizeError(err error) error {
	if err == nil {
		return nil
	}
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) {
		switch mysqlErr.Number {
		case 1062: // duplicate entry
			return fmt.Errorf("%w: %s", ErrConflict, mysqlErr.Message)
		case 1452: // foreign key constraint fails on insert
			return fmt.Errorf("%w: %s", ErrNotFound, mysqlErr.Message)
		}
	}
	return err
}
