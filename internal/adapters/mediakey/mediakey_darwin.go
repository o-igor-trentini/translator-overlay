package mediakey

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework ApplicationServices -framework CoreAudio
#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>
#import <CoreAudio/CoreAudio.h>
#include <IOKit/hidsystem/ev_keymap.h>
#include <unistd.h>

static UInt32 procU32(AudioObjectID o, AudioObjectPropertySelector sel) {
	AudioObjectPropertyAddress a = {sel, kAudioObjectPropertyScopeGlobal, kAudioObjectPropertyElementMain};
	UInt32 v = 0, sz = sizeof v;
	AudioObjectGetPropertyData(o, &a, 0, NULL, &sz, &v);
	return v;
}

// anyOtherProcessPlaying reports whether another process is sending audio to an
// output device (CoreAudio process objects, macOS 14.2+).
static int anyOtherProcessPlaying(void) {
	AudioObjectPropertyAddress a = {kAudioHardwarePropertyProcessObjectList, kAudioObjectPropertyScopeGlobal, kAudioObjectPropertyElementMain};
	UInt32 sz = 0;
	if (AudioObjectGetPropertyDataSize(kAudioObjectSystemObject, &a, 0, NULL, &sz) != noErr || sz == 0) return 0;
	UInt32 n = sz / sizeof(AudioObjectID);
	AudioObjectID ids[n];
	if (AudioObjectGetPropertyData(kAudioObjectSystemObject, &a, 0, NULL, &sz, ids) != noErr) return 0;
	for (UInt32 i = 0; i < n; i++) {
		if (procU32(ids[i], kAudioProcessPropertyPID) != (UInt32)getpid() && procU32(ids[i], kAudioProcessPropertyIsRunningOutput)) return 1;
	}
	return 0;
}

static void postPlayKey(BOOL down) {
	NSEvent *e = [NSEvent otherEventWithType:NSEventTypeSystemDefined location:NSZeroPoint
		modifierFlags:(down ? 0xa00 : 0xb00) timestamp:0 windowNumber:0 context:nil subtype:8
		data1:((NX_KEYTYPE_PLAY << 16) | ((down ? 0xa : 0xb) << 8)) data2:-1];
	CGEventPost(kCGHIDEventTap, [e CGEvent]);
}

// pressPlayPause simulates the hardware play/pause key; it needs Accessibility permission.
static void pressPlayPause(void) {
	postPlayKey(YES);
	usleep(50000);
	postPlayKey(NO);
}

// accessibilityTrusted asks macOS for the Accessibility permission (showing the
// system prompt once) and reports whether it is already granted.
static int accessibilityTrusted(void) {
	return AXIsProcessTrustedWithOptions((__bridge CFDictionaryRef)@{(__bridge NSString *)kAXTrustedCheckOptionPrompt: @YES});
}
*/
import "C"

import "log/slog"

// New returns a Controller driven by the macOS media key. Playback state comes
// from CoreAudio because macOS 15.4+ blocks third-party apps from reading Now Playing.
//
// ponytail: "playing" means "some app has an open audio stream". Chrome keeps
// its stream open ~8s after a pause, so pausing by hand and opening the overlay
// within that window toggles playback back on. Muted videos are never paused.
func New(log *slog.Logger) *Controller {
	if C.accessibilityTrusted() == 0 {
		log.Warn("accessibility permission missing", "fix", "System Settings → Privacy & Security → Accessibility", "effect", "videos won't pause")
	}
	return &Controller{
		isPlaying: func() bool { return C.anyOtherProcessPlaying() != 0 },
		toggle:    func() { C.pressPlayPause() },
	}
}
