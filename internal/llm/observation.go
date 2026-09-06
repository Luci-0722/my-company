package llm

import "context"

// ObservationHooks 仅传递观测回调，不影响供应商请求或流式输出协议。
type ObservationHooks struct {
	RequestStarted func(any)
	OutputReceived func(ChunkType)
	ResponseModel  func(string)
}

type observationHooksKey struct{}

func WithObservationHooks(ctx context.Context, hooks ObservationHooks) context.Context {
	return context.WithValue(ctx, observationHooksKey{}, hooks)
}

// ObserveRequest 在供应商即将发送已规范化的请求时调用。
func ObserveRequest(ctx context.Context, body any) {
	defer func() { _ = recover() }()
	if hooks, ok := ctx.Value(observationHooksKey{}).(ObservationHooks); ok && hooks.RequestStarted != nil {
		hooks.RequestStarted(body)
	}
}

// ObserveOutput 在解码有效增量时调用，工具参数尚未拼完整也算首输出。
func ObserveOutput(ctx context.Context, kind ChunkType) {
	defer func() { _ = recover() }()
	if hooks, ok := ctx.Value(observationHooksKey{}).(ObservationHooks); ok && hooks.OutputReceived != nil {
		hooks.OutputReceived(kind)
	}
}

func ObserveResponseModel(ctx context.Context, model string) {
	defer func() { _ = recover() }()
	if hooks, ok := ctx.Value(observationHooksKey{}).(ObservationHooks); ok && hooks.ResponseModel != nil && model != "" {
		hooks.ResponseModel(model)
	}
}

// FailStream 标记发生在 Recv 外的超时或业务读取失败，不发起任何额外请求。
func FailStream(stream Stream, err error) {
	if observed, ok := stream.(interface{ Fail(error) }); ok {
		observed.Fail(err)
	}
}
