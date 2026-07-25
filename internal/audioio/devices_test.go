package audioio

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveFFmpegPathPrefersConfiguredThenBundled(t *testing.T) {
	tempDir := t.TempDir()
	configured := filepath.Join(tempDir, "configured-ffmpeg")
	bundled := filepath.Join(tempDir, "ffmpeg")
	if err := os.WriteFile(configured, []byte("configured"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bundled, []byte("bundled"), 0o755); err != nil {
		t.Fatal(err)
	}
	lookup := func(string) (string, error) {
		return "", errors.New("not found")
	}
	got, err := resolveFFmpegPath(configured, filepath.Join(tempDir, "nocode"), "darwin", func(string) string { return "" }, lookup)
	if err != nil || got != configured {
		t.Fatalf("configured path = %q, err = %v", got, err)
	}
	got, err = resolveFFmpegPath("", filepath.Join(tempDir, "nocode"), "darwin", func(string) string { return "" }, lookup)
	if err != nil || got != bundled {
		t.Fatalf("bundled path = %q, err = %v", got, err)
	}
}

func TestResolveFFmpegPathFallsBackToEnvironmentAndPATH(t *testing.T) {
	tempDir := t.TempDir()
	environment := filepath.Join(tempDir, "environment-ffmpeg")
	pathBinary := filepath.Join(tempDir, "path-ffmpeg")
	for _, path := range []string{environment, pathBinary} {
		if err := os.WriteFile(path, []byte(path), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got, err := resolveFFmpegPath("", filepath.Join(tempDir, "missing", "nocode"), "darwin", func(name string) string {
		if name == "NOCODE_FFMPEG_PATH" {
			return environment
		}
		return ""
	}, func(string) (string, error) {
		return pathBinary, nil
	})
	if err != nil || got != environment {
		t.Fatalf("environment path = %q, err = %v", got, err)
	}
	got, err = resolveFFmpegPath("", filepath.Join(tempDir, "missing", "nocode"), "darwin", func(string) string { return "" }, func(string) (string, error) {
		return pathBinary, nil
	})
	if err != nil || got != pathBinary {
		t.Fatalf("PATH path = %q, err = %v", got, err)
	}
}

func TestResolveFFmpegPathAcceptsPackagedWindowsExecutableWithoutUnixMode(t *testing.T) {
	tempDir := t.TempDir()
	bundled := filepath.Join(tempDir, "ffmpeg.exe")
	if err := os.WriteFile(bundled, []byte("windows"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := resolveFFmpegPath("", filepath.Join(tempDir, "MyCompany.exe"), "windows", func(string) string { return "" }, func(string) (string, error) {
		return "", errors.New("not found")
	})
	if err != nil || got != bundled {
		t.Fatalf("windows bundled path = %q, err = %v", got, err)
	}
}

func TestResolveFFmpegPathRejectsMissingOrNonExecutableConfiguredFile(t *testing.T) {
	tempDir := t.TempDir()
	nonExecutable := filepath.Join(tempDir, "ffmpeg")
	if err := os.WriteFile(nonExecutable, []byte("not executable"), 0o644); err != nil {
		t.Fatal(err)
	}
	lookup := func(string) (string, error) {
		return "", errors.New("not found")
	}
	for _, configured := range []string{filepath.Join(tempDir, "missing"), nonExecutable} {
		if _, err := resolveFFmpegPath(configured, "", "darwin", func(string) string { return "" }, lookup); !errors.Is(err, ErrFFmpegNotFound) {
			t.Fatalf("configured %q error = %v", configured, err)
		}
	}
}

func TestParseDirectShowDevicesKeepsUnicodeNamesAndAlternativeIDs(t *testing.T) {
	output := `[dshow @ 000001] "Integrated Camera" (video)
[dshow @ 000001]   Alternative name "@device_pnp_camera"
[dshow @ 000001] "麦克风 (USB Audio)" (audio)
[dshow @ 000001]   Alternative name "@device_cm_audio"
[dshow @ 000001] "麦克风 (USB Audio)" (audio)`
	audio, video := parseDirectShowDevices(output)
	if len(audio) != 2 || len(video) != 1 {
		t.Fatalf("audio = %#v, video = %#v", audio, video)
	}
	if audio[0].name != "麦克风 (USB Audio)" || audio[0].alternative != "@device_cm_audio" {
		t.Fatalf("first audio = %#v", audio[0])
	}
	if video[0].alternative != "@device_pnp_camera" {
		t.Fatalf("video = %#v", video[0])
	}
}

func TestDirectShowDeviceIDsStayDistinctForDuplicateNames(t *testing.T) {
	devices := directShowDevices([]directShowDevice{
		{name: "同名麦克风", kind: "audio"},
		{name: "同名麦克风", kind: "audio"},
	}, directShowInputPrefix)
	if len(devices) != 2 || devices[0].ID == devices[1].ID {
		t.Fatalf("devices = %#v", devices)
	}
	if !strings.HasPrefix(devices[0].ID, directShowInputPrefix) {
		t.Fatalf("device ID = %q", devices[0].ID)
	}
}

func TestWindowsOutputDeviceIDRoundTrip(t *testing.T) {
	id := windowsOutputDeviceID(`{0.0.0.00000000}.{设备 1}`)
	got, err := decodeWindowsOutputDeviceID(id)
	if err != nil || got != `{0.0.0.00000000}.{设备 1}` {
		t.Fatalf("decoded = %q, err = %v", got, err)
	}
}

func TestParseInputDevicesKeepsChineseNamesAndDuplicateOrder(t *testing.T) {
	output := `[AVFoundation indev @ 0x1] AVFoundation video devices:
[AVFoundation indev @ 0x1] [0] MacBook Air相机
[AVFoundation indev @ 0x1] AVFoundation audio devices:
[AVFoundation indev @ 0x1] [0] MacBook Air麦克风
[AVFoundation indev @ 0x1] [1] 虚拟 声卡
[AVFoundation indev @ 0x1] [2] 虚拟 声卡`
	devices := parseInputDevices(output)
	if len(devices) != 3 {
		t.Fatalf("devices = %#v", devices)
	}
	if devices[1].Name != "虚拟 声卡" || devices[1].ID == devices[2].ID {
		t.Fatalf("duplicate devices = %#v", devices)
	}
}

func TestCatalogListsOnlyAvailableOutputDevicesAndResolvesUIDAfterIndexChange(t *testing.T) {
	outputListing := `[AudioToolbox @ 0x1] CoreAudio devices:
[AudioToolbox @ 0x1] [0] (null), BuiltInMicrophoneDevice
[AudioToolbox @ 0x1] [1] (null), BuiltInSpeakerDevice
[AudioToolbox @ 0x1] [2] 虚拟说设备, VirtualSpeak_UID`
	inputListing := `[AVFoundation indev @ 0x1] AVFoundation audio devices:
[AVFoundation indev @ 0x1] [0] MacBook Air麦克风`
	catalog := Catalog{
		FFmpegPath: "/fake/ffmpeg",
		RunCommand: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			joined := strings.Join(args, " ")
			if strings.Contains(joined, "-list_devices true") && strings.Contains(joined, "avfoundation") {
				return []byte(inputListing), errors.New("expected avfoundation list exit")
			}
			if strings.Contains(joined, "-list_devices true") && strings.Contains(joined, "audiotoolbox") {
				return []byte(outputListing), nil
			}
			if strings.Contains(joined, "-audio_device_index 0") {
				return nil, errors.New("input-only device")
			}
			return nil, nil
		},
	}
	devices, err := catalog.List(context.Background())
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(devices.Outputs) != 2 {
		t.Fatalf("outputs = %#v", devices.Outputs)
	}
	if devices.Outputs[0].Name != "Mac 内建扬声器" {
		t.Fatalf("built-in output = %#v", devices.Outputs[0])
	}
	resolved, err := catalog.ResolveOutput(context.Background(), outputDeviceID("VirtualSpeak_UID"))
	if err != nil {
		t.Fatalf("ResolveOutput() error = %v", err)
	}
	if resolved.Index != 2 || resolved.UID != "VirtualSpeak_UID" || resolved.Name != "虚拟说设备" {
		t.Fatalf("resolved = %#v", resolved)
	}
}

func TestCatalogResolvesInputByStableNameOccurrence(t *testing.T) {
	inputListing := `[AVFoundation indev @ 0x1] AVFoundation audio devices:
[AVFoundation indev @ 0x1] [0] 麦克风
[AVFoundation indev @ 0x1] [1] 虚拟听设备
[AVFoundation indev @ 0x1] [2] 虚拟听设备`
	outputListing := `[AudioToolbox @ 0x1] CoreAudio devices:
[AudioToolbox @ 0x1] [0] 扬声器, Speaker_UID`
	catalog := Catalog{
		FFmpegPath: "/fake/ffmpeg",
		RunCommand: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			joined := strings.Join(args, " ")
			if strings.Contains(joined, "avfoundation") {
				return []byte(inputListing), errors.New("expected avfoundation list exit")
			}
			if strings.Contains(joined, "-list_devices true") {
				return []byte(outputListing), nil
			}
			return nil, nil
		},
	}
	resolved, err := catalog.ResolveInput(context.Background(), inputDeviceID("虚拟听设备", 1))
	if err != nil {
		t.Fatalf("ResolveInput() error = %v", err)
	}
	if resolved.Index != 2 || resolved.Specifier != ":2" {
		t.Fatalf("resolved = %#v", resolved)
	}
}
