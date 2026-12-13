// Package secretout hands a secret to the operator without putting it on the
// screen by default. On macOS it copies the secret to the clipboard via pbcopy
// (on stdin, never in argv) and schedules a background clear after
// ClipboardClearAfter if the clipboard still holds the same secret (compared
// by SHA-256 hash). Passing show=true prints the secret to the writer with a
// scrollback warning.
package secretout

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// ClipboardClearAfter is how long a copied secret stays on the clipboard.
const ClipboardClearAfter = 45 * time.Second

// Deliver hands secret (labeled by what) to the operator. When show is true it
// prints to w with a scrollback warning; otherwise it copies to the clipboard
// and schedules an automatic clear.
func Deliver(w io.Writer, what, secret string, show bool, laterCmd string) error {
	if show {
		fmt.Fprintf(w, "WARN: %s (shown because of --show-secrets; it is now in this terminal's scrollback)\n", what)
		fmt.Fprintln(w, secret)
		return nil
	}
	if err := copyToClipboard(secret); err != nil {
		fmt.Fprintf(w, "WARN: %s: not shown, clipboard unavailable (%v)\n", what, err)
		if laterCmd != "" {
			fmt.Fprintf(w, "  show it: %s --show-secrets\n", laterCmd)
		}
		return err
	}
	scheduleClear(secret)
	fmt.Fprintf(w, "OK: %s: copied to clipboard (not shown; auto-clears in %ds)\n", what, int(ClipboardClearAfter.Seconds()))
	if laterCmd != "" {
		fmt.Fprintf(w, "  again later: %s\n", laterCmd)
	}
	return nil
}

func copyToClipboard(secret string) error {
	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader(secret)
	return cmd.Run()
}

// scheduleClear empties the clipboard after ClipboardClearAfter if it still
// holds secret (compared by SHA-256 hash), in a detached process that outlives
// this command.
func scheduleClear(secret string) {
	sum := sha256.Sum256([]byte(secret))
	want := hex.EncodeToString(sum[:])
	script := "sleep " + strconv.Itoa(int(ClipboardClearAfter.Seconds())) +
		`; [ "$(pbpaste | shasum -a 256 | cut -d' ' -f1)" = "` + want + `" ] && pbcopy </dev/null`
	cmd := exec.Command("sh", "-c", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	_ = cmd.Start()
}
