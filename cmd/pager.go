package cmd

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
)

type pagerWriter struct {
	fields         []string
	stdout, stderr io.Writer
	dst            io.Writer
	stdin          io.WriteCloser
	cmd            *exec.Cmd
}

func (pw *pagerWriter) Write(p []byte) (int, error) {
	if pw.dst == nil {
		// Bypass pager for Sixel graphics (DCS ESC P), which pagers mangle.
		if bytes.HasPrefix(p, []byte("\x1bP")) {
			pw.dst = pw.stdout
		} else {
			c := exec.Command(pw.fields[0], pw.fields[1:]...)
			c.Stdout = pw.stdout
			c.Stderr = pw.stderr
			if os.Getenv("LESS") == "" {
				c.Env = append(os.Environ(), "LESS=FRX")
			}
			stdin, err := c.StdinPipe()
			if err != nil {
				return 0, err
			}
			if err := c.Start(); err != nil {
				_ = stdin.Close()
				return 0, err
			}
			pw.cmd = c
			pw.stdin = stdin
			pw.dst = stdin
		}
	}
	return pw.dst.Write(p)
}

func (pw *pagerWriter) Close() error {
	if pw.cmd == nil {
		return nil
	}
	_ = pw.stdin.Close()
	return pw.cmd.Wait()
}

func openPager(mode, pagerCmd string, isTTY bool, stdout, stderr io.Writer) (io.Writer, func() error, bool, error) {
	noop := func() error { return nil }

	switch mode {
	case "never":
		return stdout, noop, false, nil
	case "auto":
		if !isTTY {
			return stdout, noop, false, nil
		}
	case "always":
	default:
		return nil, nil, false, fmt.Errorf("invalid paging mode: %q (must be auto, always, or never)", mode)
	}

	// ponytail: strings.Fields splits on whitespace; quoted pager args need shlex if ever needed
	fields := strings.Fields(pagerCmd)
	if len(fields) == 0 {
		if _, err := exec.LookPath("less"); err != nil {
			return stdout, noop, false, nil
		}
		fields = []string{"less"}
	}

	pw := &pagerWriter{fields: fields, stdout: stdout, stderr: stderr}
	return pw, pw.Close, true, nil
}

func hasImageFile(paths []string) bool {
	var buf [512]byte
	for _, p := range paths {
		fi, err := os.Stat(p)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		n, _ := f.Read(buf[:])
		_ = f.Close()
		if strings.HasPrefix(http.DetectContentType(buf[:n]), "image/") {
			return true
		}
	}
	return false
}
