package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"nocode_go/internal/domain"
	"nocode_go/internal/speech"
)

const (
	pcmSampleRate = 24000
	pcmChannels   = 1
	pcmBits       = 16
)

func main() {
	configPath := flag.String("config", filepath.Join(userHomeDir(), ".nocode", "config.yaml"), "项目配置文件")
	scriptPath := flag.String("script", "docs/promo/my-company-douyin/narration.tsv", "旁白分段脚本")
	outputDir := flag.String("out", "tmp/douyin-promo/voice", "旁白输出目录")
	flag.Parse()

	settings, err := loadSettings(*configPath)
	if err != nil {
		fatal(err)
	}
	synthesizer, err := synthesizerFromSettings(settings)
	if err != nil {
		fatal(err)
	}
	segments, err := loadSegments(*scriptPath)
	if err != nil {
		fatal(err)
	}
	if err := os.MkdirAll(*outputDir, 0o755); err != nil {
		fatal(fmt.Errorf("创建旁白目录失败: %w", err))
	}

	fmt.Printf("使用当前项目语音配置生成旁白：model=%s voice=%s language=%s\n", synthesizer.Model, synthesizer.Voice, synthesizer.Language)
	for _, segment := range segments {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		var pcm bytes.Buffer
		err := synthesizer.Stream(ctx, speech.SynthesisRequest{Text: segment.Text}, func(chunk []byte) error {
			_, writeErr := pcm.Write(chunk)
			return writeErr
		})
		cancel()
		if err != nil {
			fatal(fmt.Errorf("生成第 %s 段旁白失败: %w", segment.ID, err))
		}
		outputPath := filepath.Join(*outputDir, segment.ID+".wav")
		if err := writePCM16WAV(outputPath, pcm.Bytes()); err != nil {
			fatal(err)
		}
		fmt.Printf("已生成 %s\n", outputPath)
	}
}

type segment struct {
	ID   string
	Text string
}

func loadSegments(path string) ([]segment, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开旁白脚本失败: %w", err)
	}
	defer file.Close()

	segments := make([]segment, 0, 10)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
			return nil, fmt.Errorf("旁白脚本格式错误: %q", line)
		}
		segments = append(segments, segment{ID: strings.TrimSpace(parts[0]), Text: strings.TrimSpace(parts[1])})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取旁白脚本失败: %w", err)
	}
	if len(segments) == 0 {
		return nil, fmt.Errorf("旁白脚本为空")
	}
	return segments, nil
}

func loadSettings(path string) (domain.Settings, error) {
	settings := domain.DefaultSettings()
	data, err := os.ReadFile(path)
	if err != nil {
		return domain.Settings{}, fmt.Errorf("读取项目配置失败: %w", err)
	}
	if err := yaml.Unmarshal(data, &settings); err != nil {
		return domain.Settings{}, fmt.Errorf("解析项目配置失败: %w", err)
	}
	return settings, nil
}

func synthesizerFromSettings(settings domain.Settings) (speech.QwenTTSSynthesizer, error) {
	tts := settings.TextToSpeech
	apiKey := firstNonEmpty(os.Getenv("NOCODE_TTS_API_KEY"), tts.APIKey, os.Getenv("NOCODE_TRANSCRIPTION_API_KEY"), settings.Transcription.APIKey)
	workspaceID := firstNonEmpty(os.Getenv("NOCODE_TTS_WORKSPACE_ID"), tts.WorkspaceID, os.Getenv("NOCODE_TRANSCRIPTION_WORKSPACE_ID"), settings.Transcription.WorkspaceID)
	endpoint := firstNonEmpty(os.Getenv("NOCODE_TTS_ENDPOINT"), tts.Endpoint)
	if apiKey == "" || (workspaceID == "" && endpoint == "") {
		return speech.QwenTTSSynthesizer{}, fmt.Errorf("请先在公司管理的语音设置中配置阿里语音合成 API Key 和 Workspace ID")
	}
	return speech.QwenTTSSynthesizer{
		Endpoint:     endpoint,
		APIKey:       apiKey,
		WorkspaceID:  workspaceID,
		Model:        firstNonEmpty(os.Getenv("NOCODE_TTS_MODEL"), tts.Model),
		Voice:        firstNonEmpty(os.Getenv("NOCODE_TTS_VOICE"), tts.Voice),
		Language:     firstNonEmpty(os.Getenv("NOCODE_TTS_LANGUAGE"), tts.Language),
		Instructions: tts.Instructions,
		Timeout:      60 * time.Second,
	}, nil
}

func writePCM16WAV(path string, pcm []byte) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("创建旁白文件失败: %w", err)
	}
	defer file.Close()

	byteRate := uint32(pcmSampleRate * pcmChannels * pcmBits / 8)
	blockAlign := uint16(pcmChannels * pcmBits / 8)
	dataSize := uint32(len(pcm))
	if _, err := file.WriteString("RIFF"); err != nil {
		return err
	}
	for _, value := range []any{
		uint32(36) + dataSize,
		[4]byte{'W', 'A', 'V', 'E'},
		[4]byte{'f', 'm', 't', ' '},
		uint32(16),
		uint16(1),
		uint16(pcmChannels),
		uint32(pcmSampleRate),
		byteRate,
		blockAlign,
		uint16(pcmBits),
		[4]byte{'d', 'a', 't', 'a'},
		dataSize,
	} {
		if err := binary.Write(file, binary.LittleEndian, value); err != nil {
			return fmt.Errorf("写入 WAV 文件头失败: %w", err)
		}
	}
	if _, err := file.Write(pcm); err != nil {
		return fmt.Errorf("写入旁白音频失败: %w", err)
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func userHomeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return home
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
