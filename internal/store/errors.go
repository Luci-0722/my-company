package store

import "errors"

// ErrNotFound 表示请求的记录不存在。
var ErrNotFound = errors.New("not found")

// ErrAlreadyExists 表示请求创建的记录已经存在。
var ErrAlreadyExists = errors.New("already exists")

// ErrConflict 表示记录已被其他执行者更新。
var ErrConflict = errors.New("conflict")

// ErrRewriteNotCancelled 表示目标轮次不是已取消状态，无法重写。
var ErrRewriteNotCancelled = errors.New("turn not cancelled")

// ErrRewriteNotHuman 表示目标轮次不是人类聊天轮次，无法重写。
var ErrRewriteNotHuman = errors.New("turn not human")

// ErrRewriteNotLatest 表示目标轮次不是该 Agent 的最新轮次，无法重写。
var ErrRewriteNotLatest = errors.New("turn not latest")
