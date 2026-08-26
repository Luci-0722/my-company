//go:build darwin && cgo

package clipboardfiles

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework Foundation
#include <AppKit/AppKit.h>
#include <stdlib.h>
#include <string.h>

static char *nocode_clipboard_file_urls_json(void) {
    @autoreleasepool {
        NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
        NSDictionary *options = @{ NSPasteboardURLReadingFileURLsOnlyKey: @YES };
        NSArray<NSURL *> *urls = [pasteboard readObjectsForClasses:@[[NSURL class]] options:options];
        NSMutableArray<NSString *> *paths = [NSMutableArray arrayWithCapacity:urls.count];
        for (NSURL *url in urls) {
            if (url.isFileURL && url.path != nil) {
                [paths addObject:url.path];
            }
        }
        NSData *json = [NSJSONSerialization dataWithJSONObject:paths options:0 error:nil];
        if (json == nil) {
            return NULL;
        }
        char *result = malloc(json.length + 1);
        if (result == NULL) {
            return NULL;
        }
        memcpy(result, json.bytes, json.length);
        result[json.length] = '\0';
        return result;
    }
}
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"unsafe"
)

func platformClipboardSupported() bool {
	return true
}

func readPlatformClipboardPaths() ([]string, error) {
	raw := C.nocode_clipboard_file_urls_json()
	if raw == nil {
		return nil, fmt.Errorf("读取系统剪贴板失败")
	}
	defer C.free(unsafe.Pointer(raw))
	paths := []string{}
	if err := json.Unmarshal([]byte(C.GoString(raw)), &paths); err != nil {
		return nil, fmt.Errorf("解析系统剪贴板失败: %w", err)
	}
	return paths, nil
}
