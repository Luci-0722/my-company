package api

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"nocode_go/internal/speech"
)

type fakeSpeechTranscriber struct {
	request speech.TranscriptionRequest
	text    string
	err     error
}

type fakeSpeechSynthesizer struct {
	request     speech.SynthesisRequest
	audio       speech.SynthesisResponse
	chunks      [][]byte
	err         error
	synthesizeN int
	streamN     int
}

func (f *fakeSpeechTranscriber) Transcribe(ctx context.Context, request speech.TranscriptionRequest) (string, error) {
	f.request = request
	if f.err != nil {
		return "", f.err
	}
	return f.text, nil
}

func (f *fakeSpeechSynthesizer) Synthesize(ctx context.Context, request speech.SynthesisRequest) (speech.SynthesisResponse, error) {
	f.request = request
	f.synthesizeN++
	if f.err != nil {
		return speech.SynthesisResponse{}, f.err
	}
	return f.audio, nil
}

func (f *fakeSpeechSynthesizer) Stream(ctx context.Context, request speech.SynthesisRequest, handle speech.AudioChunkHandler) error {
	f.request = request
	f.streamN++
	if f.err != nil {
		return f.err
	}
	for _, chunk := range f.chunks {
		if err := handle(chunk); err != nil {
			return err
		}
	}
	return nil
}

func TestAudioTranscriptionEndpointReturnsText(t *testing.T) {
	server := newTestServer()
	fake := &fakeSpeechTranscriber{text: "请秘书安排明天上午的会"}
	server.speechTranscriber = fake

	response := performAudioTranscription(t, server.Routes(), []byte{1, 2, 3}, "voice.wav")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Text != "请秘书安排明天上午的会" {
		t.Fatalf("text = %q", body.Text)
	}
	if string(fake.request.Audio) != string([]byte{1, 2, 3}) {
		t.Fatalf("audio = %v", fake.request.Audio)
	}
	if fake.request.Format != "wav" || fake.request.SampleRate != 16000 {
		t.Fatalf("request = %#v", fake.request)
	}
}

func TestAudioTranscriptionEndpointRejectsMissingAudio(t *testing.T) {
	server := newTestServer()
	response := performAudioTranscription(t, server.Routes(), nil, "")

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	if !bytes.Contains(response.Body.Bytes(), []byte("请选择要转写的语音")) {
		t.Fatalf("body = %s", response.Body.String())
	}
}

func TestAudioTranscriptionEndpointRequiresConfiguration(t *testing.T) {
	server := newTestServer()
	response := performAudioTranscription(t, server.Routes(), []byte{1, 2, 3}, "voice.wav")

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	if !bytes.Contains(response.Body.Bytes(), []byte("请先配置阿里语音识别")) {
		t.Fatalf("body = %s", response.Body.String())
	}
}

func TestAudioSpeechEndpointReturnsAudio(t *testing.T) {
	server := newTestServer()
	fake := &fakeSpeechSynthesizer{
		audio: speech.SynthesisResponse{Audio: []byte("fake-audio"), ContentType: "audio/mpeg"},
	}
	server.speechSynthesizer = fake

	response := performJSON(t, server.Routes(), http.MethodPost, "/api/audio/speech", map[string]any{
		"text":         "路总，会议已经安排好了。",
		"agent_id":     "assistant-1",
		"instructions": "冷静、干练地朗读。",
	})

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); got != "audio/mpeg" {
		t.Fatalf("content type = %q", got)
	}
	if response.Body.String() != "fake-audio" {
		t.Fatalf("body = %q", response.Body.String())
	}
	if fake.synthesizeN != 1 {
		t.Fatalf("synthesizeN = %d", fake.synthesizeN)
	}
	if fake.request.Text != "路总，会议已经安排好了。" || fake.request.AgentID != "assistant-1" || fake.request.Instructions != "冷静、干练地朗读。" {
		t.Fatalf("request = %#v", fake.request)
	}
}

func TestAudioSpeechEndpointRequiresConfiguration(t *testing.T) {
	server := newTestServer()
	response := performJSON(t, server.Routes(), http.MethodPost, "/api/audio/speech", map[string]any{
		"text": "请朗读这句话",
	})

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	if !bytes.Contains(response.Body.Bytes(), []byte("请先配置阿里语音合成")) {
		t.Fatalf("body = %s", response.Body.String())
	}
}

func TestAudioSpeechStreamEndpointStreamsPCMChunks(t *testing.T) {
	server := newTestServer()
	fake := &fakeSpeechSynthesizer{
		chunks: [][]byte{{1, 2, 3, 4}, {5, 6}},
	}
	server.speechSynthesizer = fake

	response := performJSON(t, server.Routes(), http.MethodPost, "/api/audio/speech/stream", map[string]any{
		"text":     "路总，会议已经安排好了。",
		"agent_id": "assistant-1",
	})

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); got != "audio/pcm" {
		t.Fatalf("content type = %q", got)
	}
	if got := response.Header().Get("X-Audio-Sample-Rate"); got != "24000" {
		t.Fatalf("sample rate = %q", got)
	}
	if string(response.Body.Bytes()) != string([]byte{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("body = %v", response.Body.Bytes())
	}
	if fake.streamN != 1 || fake.request.AgentID != "assistant-1" {
		t.Fatalf("stream request = %#v streamN=%d", fake.request, fake.streamN)
	}
}

func performAudioTranscription(t *testing.T, handler http.Handler, audio []byte, filename string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if filename != "" {
		part, err := writer.CreateFormFile("audio", filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(audio); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/audio/transcriptions", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	handler.ServeHTTP(response, request)
	return response
}
