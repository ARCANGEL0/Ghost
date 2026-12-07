//go:build (linux || darwin || windows) && !arm && !386 && !ios && !android

package model

import (
	"os"
	"os/exec"
	"runtime"

	"github.com/aymanbagabas/go-nativeclipboard"
)

func readClipboard(f clipboardFormat) ([]byte, error) {
	if runtime.GOOS == "linux" && (os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("XDG_SESSION_TYPE") == "wayland") {
		if data, err := readWaylandClipboard(f); err == nil {
			return data, nil
		}
	}

	switch f {
	case clipboardFormatText:
		return nativeclipboard.Text.Read()
	case clipboardFormatImage:
		return nativeclipboard.Image.Read()
	}
	return nil, errClipboardUnknownFormat
}

func readWaylandClipboard(f clipboardFormat) ([]byte, error) {
	args := []string{"--no-newline"}
	if f == clipboardFormatImage {
		args = append(args, "--type", "image/png")
	}
	return exec.Command("wl-paste", args...).Output()
}
