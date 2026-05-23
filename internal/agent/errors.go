package agent

import "errors"

// ErrMissingRunner 表示 agent 没有可用运行器。
var ErrMissingRunner = errors.New("missing agent runner")
