package api

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"nocode_go/internal/speech"
)

const (
	mobileVoiceRequestBodyLimit = 3 << 20
	mobileVoiceSampleRate       = 16000
	mobileVoiceChannels         = 1
	mobileVoiceBitsPerSample    = 16
	mobileVoiceMaximumSeconds   = 60
	mobileVoiceMaximumDataBytes = mobileVoiceSampleRate * mobileVoiceChannels * (mobileVoiceBitsPerSample / 8) * mobileVoiceMaximumSeconds
	// 为 WAV 的可选元数据块保留少量头部空间，实际语音时长仍按 data 块严格计算。
	mobileVoiceMaximumFileBytes = mobileVoiceMaximumDataBytes + (64 << 10)
)

var (
	errMobileVoiceInvalidAudio = errors.New("语音内容格式不正确，请重试")
	errMobileVoiceTooLarge     = errors.New("单次语音不能超过 60 秒")
	errMobileVoiceEmpty        = errors.New("没有录到语音内容")
)

type mobileVoiceTranscriptionRequest struct {
	Audio []byte `json:"audio"`
}

// handleMobileSecretaryTranscription 只接受 iPhone 生成的 16kHz 单声道 PCM16 WAV。
// 音频仅在当前请求内存中使用，不写入本地文件或消息记录。
func (s *Server) handleMobileSecretaryTranscription(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, mobileVoiceRequestBodyLimit)
	var request mobileVoiceTranscriptionRequest
	if err := readJSON(r, &request); err != nil {
		var maximumBytesError *http.MaxBytesError
		if errors.As(err, &maximumBytesError) {
			writeError(w, http.StatusRequestEntityTooLarge, errMobileVoiceTooLarge)
			return
		}
		writeError(w, http.StatusBadRequest, errMobileVoiceInvalidAudio)
		return
	}
	if len(request.Audio) > mobileVoiceMaximumFileBytes {
		writeError(w, http.StatusRequestEntityTooLarge, errMobileVoiceTooLarge)
		return
	}
	if err := validateMobileVoiceWAV(request.Audio); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, errMobileVoiceTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		writeError(w, status, err)
		return
	}

	transcriber, err := s.audioTranscriber(r.Context())
	if err != nil {
		if strings.Contains(err.Error(), "请先配置") {
			writeError(w, http.StatusServiceUnavailable, fmt.Errorf("Mac 尚未配置语音识别，请在 Mac 的语音设置中完成配置"))
			return
		}
		writeError(w, http.StatusServiceUnavailable, fmt.Errorf("语音识别暂时不可用，请稍后重试"))
		return
	}

	text, err := transcriber.Transcribe(r.Context(), speech.TranscriptionRequest{
		Audio:      request.Audio,
		Format:     "wav",
		SampleRate: mobileVoiceSampleRate,
		Languages:  []string{"zh", "en"},
	})
	if err != nil {
		safeError := safeTranscriptionError(err)
		if strings.Contains(safeError.Error(), "没有识别到") || strings.Contains(safeError.Error(), "没有收到") {
			writeError(w, http.StatusUnprocessableEntity, fmt.Errorf("没有识别到语音内容"))
			return
		}
		writeError(w, http.StatusBadGateway, fmt.Errorf("语音转文字失败，请稍后重试"))
		return
	}
	text = strings.TrimSpace(text)
	if text == "" {
		writeError(w, http.StatusUnprocessableEntity, fmt.Errorf("没有识别到语音内容"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"text": text})
}

func validateMobileVoiceWAV(audio []byte) error {
	if len(audio) == 0 {
		return errMobileVoiceEmpty
	}
	if len(audio) > mobileVoiceMaximumFileBytes {
		return errMobileVoiceTooLarge
	}
	if len(audio) < 44 || string(audio[0:4]) != "RIFF" || string(audio[8:12]) != "WAVE" {
		return errMobileVoiceInvalidAudio
	}
	declaredSize := int(binary.LittleEndian.Uint32(audio[4:8])) + 8
	if declaredSize != len(audio) {
		return errMobileVoiceInvalidAudio
	}

	foundFormat := false
	foundData := false
	for offset := 12; offset+8 <= len(audio); {
		chunkID := string(audio[offset : offset+4])
		chunkSize := int(binary.LittleEndian.Uint32(audio[offset+4 : offset+8]))
		chunkStart := offset + 8
		chunkEnd := chunkStart + chunkSize
		if chunkSize < 0 || chunkEnd < chunkStart || chunkEnd > len(audio) {
			return errMobileVoiceInvalidAudio
		}

		switch chunkID {
		case "fmt ":
			if foundFormat || chunkSize < 16 {
				return errMobileVoiceInvalidAudio
			}
			format := binary.LittleEndian.Uint16(audio[chunkStart : chunkStart+2])
			channels := binary.LittleEndian.Uint16(audio[chunkStart+2 : chunkStart+4])
			sampleRate := binary.LittleEndian.Uint32(audio[chunkStart+4 : chunkStart+8])
			byteRate := binary.LittleEndian.Uint32(audio[chunkStart+8 : chunkStart+12])
			blockAlign := binary.LittleEndian.Uint16(audio[chunkStart+12 : chunkStart+14])
			bitsPerSample := binary.LittleEndian.Uint16(audio[chunkStart+14 : chunkStart+16])
			if format != 1 || channels != mobileVoiceChannels || sampleRate != mobileVoiceSampleRate ||
				byteRate != mobileVoiceSampleRate*mobileVoiceChannels*(mobileVoiceBitsPerSample/8) ||
				blockAlign != mobileVoiceChannels*(mobileVoiceBitsPerSample/8) || bitsPerSample != mobileVoiceBitsPerSample {
				return errMobileVoiceInvalidAudio
			}
			foundFormat = true
		case "data":
			if foundData || chunkSize == 0 {
				return errMobileVoiceEmpty
			}
			if chunkSize > mobileVoiceMaximumDataBytes {
				return errMobileVoiceTooLarge
			}
			if chunkSize%(mobileVoiceChannels*(mobileVoiceBitsPerSample/8)) != 0 {
				return errMobileVoiceInvalidAudio
			}
			foundData = true
		}

		offset = chunkEnd
		if chunkSize%2 != 0 {
			offset++
		}
	}
	if !foundFormat || !foundData {
		return errMobileVoiceInvalidAudio
	}
	return nil
}
