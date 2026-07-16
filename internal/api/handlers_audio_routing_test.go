package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"nocode_go/internal/audioio"
	"nocode_go/internal/events"
	"nocode_go/internal/store"
)

type fakeAudioDeviceCatalog struct {
	devices audioio.Devices
}

func (f fakeAudioDeviceCatalog) List(ctx context.Context) (audioio.Devices, error) {
	return f.devices, nil
}

func (f fakeAudioDeviceCatalog) ResolveInput(ctx context.Context, id string) (audioio.ResolvedInput, error) {
	for index, device := range f.devices.Inputs {
		if device.ID == id {
			return audioio.ResolvedInput{ID: id, Name: device.Name, Index: index, Specifier: ":" + strconv.Itoa(index)}, nil
		}
	}
	return audioio.ResolvedInput{}, audioio.ErrDeviceNotFound
}

func (f fakeAudioDeviceCatalog) ResolveOutput(ctx context.Context, id string) (audioio.ResolvedOutput, error) {
	for index, device := range f.devices.Outputs {
		if device.ID == id {
			return audioio.ResolvedOutput{ID: id, Name: device.Name, Index: index}, nil
		}
	}
	return audioio.ResolvedOutput{}, audioio.ErrDeviceNotFound
}

func TestAudioRoutingSettingsAndDeviceList(t *testing.T) {
	memStore := store.NewMemoryStore()
	server := NewServer(memStore, events.NewMemoryBus(), nil, nil)
	server.audioDevices = fakeAudioDeviceCatalog{devices: audioio.Devices{
		Inputs:  []audioio.Device{{ID: "input-1", Name: "虚拟听设备"}},
		Outputs: []audioio.Device{{ID: "output-1", Name: "虚拟说设备"}},
	}}
	handler := server.Routes()

	devicesResponse := httptest.NewRecorder()
	handler.ServeHTTP(devicesResponse, httptest.NewRequest(http.MethodGet, "/api/audio/devices", nil))
	if devicesResponse.Code != http.StatusOK {
		t.Fatalf("devices status = %d body=%s", devicesResponse.Code, devicesResponse.Body.String())
	}

	saveResponse := performJSON(t, handler, http.MethodPut, "/api/settings/audio-routing", map[string]any{
		"listen_input_device_id": "input-1",
		"speak_output_device_id": "output-1",
	})
	if saveResponse.Code != http.StatusOK {
		t.Fatalf("save status = %d body=%s", saveResponse.Code, saveResponse.Body.String())
	}
	settings, err := memStore.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if settings.AudioRouting.ListenInputDeviceID != "input-1" || settings.AudioRouting.SpeakOutputDeviceID != "output-1" {
		t.Fatalf("audio routing = %#v", settings.AudioRouting)
	}

	getResponse := httptest.NewRecorder()
	handler.ServeHTTP(getResponse, httptest.NewRequest(http.MethodGet, "/api/settings/audio-routing", nil))
	if getResponse.Code != http.StatusOK {
		t.Fatalf("get status = %d body=%s", getResponse.Code, getResponse.Body.String())
	}
	var payload struct {
		Settings map[string]string `json:"settings"`
	}
	if err := json.Unmarshal(getResponse.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Settings["listenInputDeviceId"] != "input-1" || payload.Settings["speakOutputDeviceId"] != "output-1" {
		t.Fatalf("payload = %#v", payload.Settings)
	}
}

func TestAudioRoutingRejectsMissingConfiguredDevice(t *testing.T) {
	memStore := store.NewMemoryStore()
	server := NewServer(memStore, events.NewMemoryBus(), nil, nil)
	server.audioDevices = fakeAudioDeviceCatalog{}
	response := performJSON(t, server.Routes(), http.MethodPut, "/api/settings/audio-routing", map[string]any{
		"listen_input_device_id": "missing",
	})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "音频设备当前不可用") {
		t.Fatalf("body = %s", response.Body.String())
	}
}
