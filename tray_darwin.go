//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa

extern void aiusage_create_tray();
*/
import "C"

func createTray() {
	C.aiusage_create_tray()
}

//export trayOnShow
func trayOnShow() {
	if globalApp != nil {
		globalApp.toggleWindow()
	}
}

//export trayOnQuit
func trayOnQuit() {
	if globalApp != nil {
		globalApp.quit()
	}
}
