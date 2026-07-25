//go:build windows

package audioio

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"
)

func init() {
	listWindowsOutputDevices = enumerateWindowsOutputDevices
}

func enumerateWindowsOutputDevices() ([]Device, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		return nil, fmt.Errorf("初始化 Windows 音频设备失败")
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
		return nil, fmt.Errorf("读取 Windows 音频设备失败")
	}
	defer enumerator.Release()

	var collection *wca.IMMDeviceCollection
	if err := enumerator.EnumAudioEndpoints(wca.ERender, wca.DEVICE_STATE_ACTIVE, &collection); err != nil {
		return nil, fmt.Errorf("读取 Windows 音频输出设备失败")
	}
	defer collection.Release()

	var count uint32
	if err := collection.GetCount(&count); err != nil {
		return nil, fmt.Errorf("读取 Windows 音频输出设备失败")
	}
	devices := make([]Device, 0, count)
	for index := uint32(0); index < count; index++ {
		var endpoint *wca.IMMDevice
		if err := collection.Item(index, &endpoint); err != nil {
			continue
		}
		id, name, err := windowsEndpointIdentity(endpoint)
		endpoint.Release()
		if err != nil {
			continue
		}
		devices = append(devices, Device{ID: windowsOutputDeviceID(id), Name: name})
	}
	if len(devices) == 0 {
		return nil, fmt.Errorf("没有发现可用的语音输出设备")
	}
	return devices, nil
}

func windowsEndpointIdentity(endpoint *wca.IMMDevice) (string, string, error) {
	var id string
	if err := endpoint.GetId(&id); err != nil || strings.TrimSpace(id) == "" {
		return "", "", fmt.Errorf("读取 Windows 音频设备标识失败")
	}
	var store *wca.IPropertyStore
	if err := endpoint.OpenPropertyStore(wca.STGM_READ, &store); err != nil {
		return "", "", fmt.Errorf("读取 Windows 音频设备名称失败")
	}
	defer store.Release()
	var value wca.PROPVARIANT
	if err := store.GetValue(&wca.PKEY_Device_FriendlyName, &value); err != nil {
		return "", "", fmt.Errorf("读取 Windows 音频设备名称失败")
	}
	name := strings.TrimSpace(value.String())
	if name == "" {
		name = "Windows 音频输出设备"
	}
	return id, name, nil
}
