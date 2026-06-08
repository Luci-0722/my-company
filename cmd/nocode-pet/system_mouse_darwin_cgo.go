//go:build darwin && cgo

package main

/*
#cgo LDFLAGS: -framework CoreGraphics
#include <CoreGraphics/CoreGraphics.h>

static void nocodeMouseLocation(double *x, double *y) {
	CGEventRef event = CGEventCreate(NULL);
	if (event == NULL) {
		*x = 0;
		*y = 0;
		return;
	}
	CGPoint point = CGEventGetLocation(event);
	CFRelease(event);
	*x = point.x;
	*y = point.y;
}

static int nocodeLeftMouseDown(void) {
	return CGEventSourceButtonState(kCGEventSourceStateCombinedSessionState, kCGMouseButtonLeft);
}
*/
import "C"

func systemMousePosition() (int, int, bool) {
	var x C.double
	var y C.double
	C.nocodeMouseLocation(&x, &y)
	return int(x), int(y), true
}

func systemLeftMouseDown() bool {
	return C.nocodeLeftMouseDown() != 0
}
