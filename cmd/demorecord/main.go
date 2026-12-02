//go:build linux

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"

	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	cols = 160
	rows = 40
)

func main() {
	binary := flag.String("bin", "gopull", "gopull binary to record")
	flag.Parse()

	configDir, err := os.MkdirTemp("", "gopull-demo-")
	must(err, "create config dir")
	defer os.RemoveAll(configDir)

	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	must(err, "open ptmx")

	var ptyNum uint32
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, master.Fd(), unix.TIOCGPTN, uintptr(unsafe.Pointer(&ptyNum)))
	if errno != 0 {
		must(errno, "TIOCGPTN")
	}
	slaveName := fmt.Sprintf("/dev/pts/%d", ptyNum)

	var zero uint32
	unix.Syscall(unix.SYS_IOCTL, master.Fd(), unix.TIOCSPTLCK, uintptr(unsafe.Pointer(&zero)))

	must(unix.IoctlSetWinsize(int(master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{
		Row: rows, Col: cols,
	}), "set winsize")

	slave, err := os.OpenFile(slaveName, os.O_RDWR|syscall.O_NOCTTY, 0)
	must(err, "open slave")

	cmd := exec.Command(*binary)
	cmd.Env = []string{
		"HOME=" + os.Getenv("HOME"),
		"PATH=" + os.Getenv("PATH"),
		"XDG_CONFIG_HOME=" + configDir,
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		fmt.Sprintf("COLUMNS=%d", cols),
		fmt.Sprintf("LINES=%d", rows),
	}
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid: true,
		Ctty:   int(slave.Fd()),
	}
	must(cmd.Start(), "start cmd")
	slave.Close()

	type header struct {
		Version   int               `json:"version"`
		Width     int               `json:"width"`
		Height    int               `json:"height"`
		Timestamp int64             `json:"timestamp"`
		Env       map[string]string `json:"env"`
	}
	enc := json.NewEncoder(os.Stdout)
	must(enc.Encode(header{
		Version:   2,
		Width:     cols,
		Height:    rows,
		Timestamp: time.Now().Unix(),
		Env:       map[string]string{"SHELL": "/bin/bash", "TERM": "xterm-256color"},
	}), "write header")

	start := time.Now()

	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			n, err := master.Read(buf)
			if n > 0 {
				elapsed := time.Since(start).Seconds()
				row := [3]any{elapsed, "o", string(buf[:n])}
				b, _ := json.Marshal(row)
				os.Stdout.Write(b)
				os.Stdout.Write([]byte("\n"))
			}
			if err != nil {
				return
			}
		}
	}()

	type step struct {
		wait time.Duration
		data string
	}
	steps := []step{
		{2800 * time.Millisecond, ""},
		{0, "\r"},
		{650 * time.Millisecond, ""},
		{0, "\r"},
		{650 * time.Millisecond, ""},
		{0, "\r"},
		{1200 * time.Millisecond, ""},
		{0, "\t"},
		{200 * time.Millisecond, ""},
		{0, "https://httpbin.org/get"},
		{350 * time.Millisecond, ""},
		{0, "\x12"},
		{7 * time.Second, ""},
		{0, "\x1bp"},
		{800 * time.Millisecond, ""},
		{0, "env"},
		{900 * time.Millisecond, ""},
		{0, "\x1b"},
		{700 * time.Millisecond, ""},
		{0, "\x1bo"},
		{1200 * time.Millisecond, ""},
		{0, "\x1b[B"},
		{400 * time.Millisecond, ""},
		{0, "\x1b[B"},
		{400 * time.Millisecond, ""},
		{0, "\x1b[B"},
		{400 * time.Millisecond, ""},
		{0, "\x1b"},
		{700 * time.Millisecond, ""},
		{0, "\x1bn"},
		{600 * time.Millisecond, ""},
		{0, "\t"},
		{200 * time.Millisecond, ""},
		{0, "https://httpbin.org/json"},
		{350 * time.Millisecond, ""},
		{0, "\x12"},
		{7500 * time.Millisecond, ""},
		{0, "\x1bq"},
		{600 * time.Millisecond, ""},
	}

	for _, s := range steps {
		if s.wait > 0 {
			time.Sleep(s.wait)
		}
		if s.data != "" {
			io.WriteString(master, s.data)
		}
	}

	cmd.Wait()
	<-done
}

func must(err error, msg string) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "demorecord: %s: %v\n", msg, err)
		os.Exit(1)
	}
}
