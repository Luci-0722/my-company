package audioio

import (
	"context"
	"errors"
	"strings"
	"testing"
)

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
