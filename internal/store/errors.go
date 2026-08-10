package store

import "errors"

// ErrNotFound 表示请求的记录不存在。
var ErrNotFound = errors.New("not found")

// ErrAlreadyExists 表示请求创建的记录已经存在。
var ErrAlreadyExists = errors.New("already exists")

// ErrConflict 表示记录已被其他执行者更新。
var ErrConflict = errors.New("conflict")
