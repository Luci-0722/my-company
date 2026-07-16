package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"nocode_go/internal/audioio"
	"nocode_go/internal/domain"
)

type audioDeviceCatalog interface {
	List(ctx context.Context) (audioio.Devices, error)
	ResolveInput(ctx context.Context, id string) (audioio.ResolvedInput, error)
	ResolveOutput(ctx context.Context, id string) (audioio.ResolvedOutput, error)
}

type saveAudioRoutingSettingsRequest struct {
	ListenInputDeviceID string `json:"listen_input_device_id"`
	SpeakOutputDeviceID string `json:"speak_output_device_id"`
}

func (s *Server) handleAudioDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := s.audioDeviceCatalog().List(r.Context())
	if err != nil {
		writeError(w, http.StatusBadRequest, safeAudioDeviceError(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
}

func (s *Server) handleAudioRoutingSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取音频路由设置失败"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": audioRoutingSettingsPayload(settings.AudioRouting)})
}

func (s *Server) handleSaveAudioRoutingSettings(w http.ResponseWriter, r *http.Request) {
	var req saveAudioRoutingSettingsRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("音频路由设置格式不正确"))
		return
	}
	next := domain.AudioRoutingSettings{
		ListenInputDeviceID: strings.TrimSpace(req.ListenInputDeviceID),
		SpeakOutputDeviceID: strings.TrimSpace(req.SpeakOutputDeviceID),
	}
	catalog := s.audioDeviceCatalog()
	if next.ListenInputDeviceID != "" {
		if _, err := catalog.ResolveInput(r.Context(), next.ListenInputDeviceID); err != nil {
			writeError(w, http.StatusBadRequest, safeAudioDeviceError(err))
			return
		}
	}
	if next.SpeakOutputDeviceID != "" {
		if _, err := catalog.ResolveOutput(r.Context(), next.SpeakOutputDeviceID); err != nil {
			writeError(w, http.StatusBadRequest, safeAudioDeviceError(err))
			return
		}
	}
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		settings.AudioRouting = next
		return settings, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("保存音频路由设置失败"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": audioRoutingSettingsPayload(settings.AudioRouting)})
}

func (s *Server) audioDeviceCatalog() audioDeviceCatalog {
	if s.audioDevices != nil {
		return s.audioDevices
	}
	return audioio.Catalog{}
}

func audioRoutingSettingsPayload(settings domain.AudioRoutingSettings) map[string]any {
	return map[string]any{
		"listenInputDeviceId": strings.TrimSpace(settings.ListenInputDeviceID),
		"speakOutputDeviceId": strings.TrimSpace(settings.SpeakOutputDeviceID),
	}
}

func safeAudioDeviceError(err error) error {
	switch {
	case errors.Is(err, audioio.ErrFFmpegNotFound):
		return fmt.Errorf("没有找到 FFmpeg，请先安装或配置 FFmpeg")
	case errors.Is(err, audioio.ErrDeviceNotFound):
		return fmt.Errorf("已选择的音频设备当前不可用，请刷新设备后重新选择")
	case strings.Contains(err.Error(), "当前系统暂不支持"):
		return fmt.Errorf("当前系统暂不支持本机音频设备选择")
	default:
		return fmt.Errorf("读取本机音频设备失败，请稍后重试")
	}
}
