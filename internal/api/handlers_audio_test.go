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

func (f *fakeSpeechTranscriber) Transcribe(ctx context.Context, request speech.TranscriptionRequest) (string, error) {
	f.request = request
	if f.err != nil {
		return "", f.err
	}
	return f.text, nil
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
