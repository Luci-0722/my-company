package llm

import "testing"

func TestObservationHooksCannotFailProvider(t *testing.T) {
	ctx := WithObservationHooks(t.Context(), ObservationHooks{
		RequestStarted: func(any) { panic("diagnostics unavailable") },
		OutputReceived: func(ChunkType) { panic("diagnostics unavailable") },
		ResponseModel:  func(string) { panic("diagnostics unavailable") },
	})
	ObserveRequest(ctx, nil)
	ObserveOutput(ctx, ChunkToolCall)
	ObserveResponseModel(ctx, "test")
}
