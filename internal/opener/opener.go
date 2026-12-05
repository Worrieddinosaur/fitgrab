// Package opener opens files in the operating system's default application.
package opener

import (
	"os/exec"
	"runtime"
	"time"
)

// Open launches filePath in the OS default handler (e.g. xdg-open on Linux).
func Open(filePath string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", filePath)
	case "darwin":
		cmd = exec.Command("open", filePath)
	default:
		cmd = exec.Command("xdg-open", filePath)
	}

	if err := cmd.Start(); err != nil {
		return err
	}

	// Give desktop launcher wrappers (xdg-open / gio / kde-open) up to 300ms to hand off via DBus,
	// without blocking if the editor process stays in the foreground.
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(300 * time.Millisecond):
		return nil
	}
}
