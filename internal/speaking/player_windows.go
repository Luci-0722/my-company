//go:build windows

package speaking

import (
	"context"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"

	"nocode_go/internal/audioio"
)

const (
	wasapiBufferDuration = wca.REFERENCE_TIME(1_000_000)
	wasapiFrameBytes     = 2
)

func defaultOutputPlayer() OutputPlayer {
	return WASAPIPlayer{}
}

// WASAPIPlayer 使用 Windows shared-mode WASAPI 播放流式 PCM。
type WASAPIPlayer struct{}

func (WASAPIPlayer) Start(ctx context.Context, device audioio.ResolvedOutput) (OutputSession, error) {
	runCtx, cancel := context.WithCancel(ctx)
	session := &wasapiOutputSession{
		ctx:    runCtx,
		cancel: cancel,
		writes: make(chan wasapiWriteRequest),
		ready:  make(chan error, 1),
		done:   make(chan struct{}),
	}
	go session.run(device)
	select {
	case err := <-session.ready:
		if err != nil {
			cancel()
			return nil, err
		}
		return session, nil
	case <-ctx.Done():
		cancel()
		return nil, ctx.Err()
	}
}

type wasapiWriteRequest struct {
	data  []byte
	reply chan error
}

type wasapiOutputSession struct {
	ctx      context.Context
	cancel   context.CancelFunc
	writes   chan wasapiWriteRequest
	ready    chan error
	done     chan struct{}
	renderFn func(audioio.ResolvedOutput) error

	mu        sync.Mutex
	closed    bool
	resultErr error
}

func (s *wasapiOutputSession) Write(chunk []byte) error {
	if len(chunk) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return io.ErrClosedPipe
	}
	request := wasapiWriteRequest{
		data:  append([]byte(nil), chunk...),
		reply: make(chan error, 1),
	}
	select {
	case s.writes <- request:
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
	select {
	case err := <-request.reply:
		return err
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
}

func (s *wasapiOutputSession) CloseInput() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	close(s.writes)
	return nil
}

func (s *wasapiOutputSession) Wait() error {
	<-s.done
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.resultErr
}

func (s *wasapiOutputSession) run(device audioio.ResolvedOutput) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	render := s.render
	if s.renderFn != nil {
		render = s.renderFn
	}
	err := render(device)
	// 先取消等待中的写入，再更新会话状态，避免渲染线程与 Write 互相等待。
	s.cancel()
	s.mu.Lock()
	s.resultErr = err
	s.closed = true
	s.mu.Unlock()
	close(s.done)
}

func (s *wasapiOutputSession) render(device audioio.ResolvedOutput) (resultErr error) {
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		s.ready <- fmt.Errorf("初始化 Windows 音频播放失败")
		return err
	}
	defer ole.CoUninitialize()

	var enumerator *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(
		wca.CLSID_MMDeviceEnumerator,
		0,
		wca.CLSCTX_ALL,
		wca.IID_IMMDeviceEnumerator,
		&enumerator,
	); err != nil {
		s.ready <- fmt.Errorf("打开 Windows 音频服务失败")
		return err
	}
	defer enumerator.Release()

	endpoint, err := findWindowsRenderEndpoint(enumerator, device.UID)
	if err != nil {
		s.ready <- err
		return err
	}
	defer endpoint.Release()

	var client *wca.IAudioClient
	if err := endpoint.Activate(wca.IID_IAudioClient, wca.CLSCTX_ALL, nil, &client); err != nil {
		s.ready <- fmt.Errorf("打开 Windows 音频输出设备失败")
		return err
	}
	defer client.Release()

	format := &wca.WAVEFORMATEX{
		WFormatTag:      wca.WAVE_FORMAT_PCM,
		NChannels:       outputChannels,
		NSamplesPerSec:  outputSampleRate,
		NAvgBytesPerSec: outputSampleRate * outputChannels * wasapiFrameBytes,
		NBlockAlign:     outputChannels * wasapiFrameBytes,
		WBitsPerSample:  16,
	}
	flags := uint32(wca.AUDCLNT_STREAMFLAGS_AUTOCONVERTPCM | wca.AUDCLNT_STREAMFLAGS_SRC_DEFAULT_QUALITY)
	if err := client.Initialize(wca.AUDCLNT_SHAREMODE_SHARED, flags, wasapiBufferDuration, 0, format, nil); err != nil {
		s.ready <- fmt.Errorf("初始化 Windows 音频输出格式失败")
		return err
	}

	var bufferFrames uint32
	if err := client.GetBufferSize(&bufferFrames); err != nil {
		s.ready <- fmt.Errorf("读取 Windows 音频缓冲区失败")
		return err
	}
	var renderer *wca.IAudioRenderClient
	if err := client.GetService(wca.IID_IAudioRenderClient, &renderer); err != nil {
		s.ready <- fmt.Errorf("启动 Windows 音频渲染失败")
		return err
	}
	defer renderer.Release()
	if err := client.Start(); err != nil {
		s.ready <- fmt.Errorf("启动 Windows 音频输出失败")
		return err
	}
	defer client.Stop()
	s.ready <- nil

	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	var pending []byte
	inputClosed := false
	for {
		if len(pending) >= wasapiFrameBytes {
			written, err := writeWASAPIPending(client, renderer, bufferFrames, pending)
			if err != nil {
				return err
			}
			pending = pending[written:]
		}
		if inputClosed && len(pending) == 0 {
			var padding uint32
			if err := client.GetCurrentPadding(&padding); err != nil {
				return err
			}
			if padding == 0 {
				return nil
			}
		}
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case request, ok := <-s.writes:
			if !ok {
				inputClosed = true
				if len(pending)%wasapiFrameBytes != 0 {
					return fmt.Errorf("Windows 音频数据长度不完整")
				}
				continue
			}
			pending = append(pending, request.data...)
			request.reply <- nil
		case <-ticker.C:
		}
	}
}

func writeWASAPIPending(client *wca.IAudioClient, renderer *wca.IAudioRenderClient, bufferFrames uint32, pending []byte) (int, error) {
	var padding uint32
	if err := client.GetCurrentPadding(&padding); err != nil {
		return 0, err
	}
	if padding >= bufferFrames {
		return 0, nil
	}
	frames := uint32(len(pending) / wasapiFrameBytes)
	if available := bufferFrames - padding; frames > available {
		frames = available
	}
	if frames == 0 {
		return 0, nil
	}
	var target *byte
	if err := renderer.GetBuffer(frames, &target); err != nil {
		return 0, err
	}
	byteCount := int(frames) * wasapiFrameBytes
	copy(unsafe.Slice(target, byteCount), pending[:byteCount])
	if err := renderer.ReleaseBuffer(frames, 0); err != nil {
		return 0, err
	}
	return byteCount, nil
}

func findWindowsRenderEndpoint(enumerator *wca.IMMDeviceEnumerator, endpointID string) (*wca.IMMDevice, error) {
	if strings.TrimSpace(endpointID) == "" {
		var endpoint *wca.IMMDevice
		if err := enumerator.GetDefaultAudioEndpoint(wca.ERender, wca.EMultimedia, &endpoint); err != nil {
			return nil, fmt.Errorf("没有找到 Windows 默认音频输出设备")
		}
		return endpoint, nil
	}
	var collection *wca.IMMDeviceCollection
	if err := enumerator.EnumAudioEndpoints(wca.ERender, wca.DEVICE_STATE_ACTIVE, &collection); err != nil {
		return nil, fmt.Errorf("读取 Windows 音频输出设备失败")
	}
	defer collection.Release()
	var count uint32
	if err := collection.GetCount(&count); err != nil {
		return nil, fmt.Errorf("读取 Windows 音频输出设备失败")
	}
	for index := uint32(0); index < count; index++ {
		var endpoint *wca.IMMDevice
		if err := collection.Item(index, &endpoint); err != nil {
			continue
		}
		var id string
		if err := endpoint.GetId(&id); err == nil && id == endpointID {
			return endpoint, nil
		}
		endpoint.Release()
	}
	return nil, audioio.ErrDeviceNotFound
}
