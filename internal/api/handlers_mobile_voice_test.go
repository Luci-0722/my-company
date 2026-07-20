package api

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"nocode_go/internal/cloudnode"
)

func TestMobileSecretaryTranscriptionUsesConfiguredTranscriber(t *testing.T) {
	server := newTestServer()
	fake := &fakeSpeechTranscriber{text: "  请整理今天的待办  "}
	server.speechTranscriber = fake
	audio := mobileVoiceTestWAV(t, mobileVoiceSampleRate, 1)
	body, err := json.Marshal(mobileVoiceTranscriptionRequest{Audio: audio})
	if err != nil {
		t.Fatal(err)
	}

	response := server.HandleCloudNodeRequest(context.Background(), cloudnode.RelayRequest{
		RequestID: "voice-request",
		Method:    http.MethodPost,
		Path:      "/api/mobile/secretary/transcriptions",
		Body:      body,
	})

	if response.Status != http.StatusOK || !strings.Contains(string(response.Body), `"text":"请整理今天的待办"`) {
		t.Fatalf("response = %#v body=%s", response, response.Body)
	}
	if !bytes.Equal(fake.request.Audio, audio) || fake.request.Format != "wav" || fake.request.SampleRate != mobileVoiceSampleRate {
		t.Fatalf("transcription request = %#v", fake.request)
	}
	if len(fake.request.Languages) != 2 || fake.request.Languages[0] != "zh" || fake.request.Languages[1] != "en" {
		t.Fatalf("languages = %#v", fake.request.Languages)
	}
}

func TestMobileSecretaryTranscriptionRejectsInvalidAndOversizedAudio(t *testing.T) {
	server := newTestServer()
	server.speechTranscriber = &fakeSpeechTranscriber{text: "不应调用"}

	invalidBody, err := json.Marshal(mobileVoiceTranscriptionRequest{Audio: []byte("not-wav")})
	if err != nil {
		t.Fatal(err)
	}
	invalid := server.HandleCloudNodeRequest(context.Background(), cloudnode.RelayRequest{
		RequestID: "invalid-voice",
		Method:    http.MethodPost,
		Path:      "/api/mobile/secretary/transcriptions",
		Body:      invalidBody,
	})
	if invalid.Status != http.StatusBadRequest || !strings.Contains(string(invalid.Body), "语音内容格式不正确") {
		t.Fatalf("invalid response = %#v body=%s", invalid, invalid.Body)
	}

	tooLongAudio := mobileVoiceTestWAV(t, mobileVoiceSampleRate, mobileVoiceMaximumSeconds+1)
	tooLongBody, err := json.Marshal(mobileVoiceTranscriptionRequest{Audio: tooLongAudio})
	if err != nil {
		t.Fatal(err)
	}
	tooLong := server.HandleCloudNodeRequest(context.Background(), cloudnode.RelayRequest{
		RequestID: "long-voice",
		Method:    http.MethodPost,
		Path:      "/api/mobile/secretary/transcriptions",
		Body:      tooLongBody,
	})
	if tooLong.Status != http.StatusRequestEntityTooLarge || !strings.Contains(string(tooLong.Body), "单次语音不能超过 60 秒") {
		t.Fatalf("too long response = %#v body=%s", tooLong, tooLong.Body)
	}
}

func TestMobileSecretaryTranscriptionReturnsSafeErrors(t *testing.T) {
	server := newTestServer()
	audio := mobileVoiceTestWAV(t, mobileVoiceSampleRate, 1)
	body, err := json.Marshal(mobileVoiceTranscriptionRequest{Audio: audio})
	if err != nil {
		t.Fatal(err)
	}

	notConfigured := server.HandleCloudNodeRequest(context.Background(), cloudnode.RelayRequest{
		RequestID: "voice-not-configured",
		Method:    http.MethodPost,
		Path:      "/api/mobile/secretary/transcriptions",
		Body:      body,
	})
	if notConfigured.Status != http.StatusServiceUnavailable || !strings.Contains(string(notConfigured.Body), "Mac 尚未配置语音识别") {
		t.Fatalf("not configured response = %#v body=%s", notConfigured, notConfigured.Body)
	}

	server.speechTranscriber = &fakeSpeechTranscriber{err: fmt.Errorf("供应商内部错误 token=secret")}
	providerFailure := server.HandleCloudNodeRequest(context.Background(), cloudnode.RelayRequest{
		RequestID: "voice-provider-failure",
		Method:    http.MethodPost,
		Path:      "/api/mobile/secretary/transcriptions",
		Body:      body,
	})
	if providerFailure.Status != http.StatusBadGateway || !strings.Contains(string(providerFailure.Body), "语音转文字失败，请稍后重试") {
		t.Fatalf("provider failure = %#v body=%s", providerFailure, providerFailure.Body)
	}
	if strings.Contains(string(providerFailure.Body), "token=secret") || strings.Contains(string(providerFailure.Body), "供应商内部错误") {
		t.Fatalf("response leaked internal error: %s", providerFailure.Body)
	}
}

func mobileVoiceTestWAV(t *testing.T, sampleRate, seconds int) []byte {
	t.Helper()
	dataSize := sampleRate * mobileVoiceChannels * (mobileVoiceBitsPerSample / 8) * seconds
	audio := make([]byte, 44+dataSize)
	copy(audio[0:4], "RIFF")
	binary.LittleEndian.PutUint32(audio[4:8], uint32(len(audio)-8))
	copy(audio[8:12], "WAVE")
	copy(audio[12:16], "fmt ")
	binary.LittleEndian.PutUint32(audio[16:20], 16)
	binary.LittleEndian.PutUint16(audio[20:22], 1)
	binary.LittleEndian.PutUint16(audio[22:24], mobileVoiceChannels)
	binary.LittleEndian.PutUint32(audio[24:28], uint32(sampleRate))
	binary.LittleEndian.PutUint32(audio[28:32], uint32(sampleRate*mobileVoiceChannels*(mobileVoiceBitsPerSample/8)))
	binary.LittleEndian.PutUint16(audio[32:34], mobileVoiceChannels*(mobileVoiceBitsPerSample/8))
	binary.LittleEndian.PutUint16(audio[34:36], mobileVoiceBitsPerSample)
	copy(audio[36:40], "data")
	binary.LittleEndian.PutUint32(audio[40:44], uint32(dataSize))
	return audio
}
