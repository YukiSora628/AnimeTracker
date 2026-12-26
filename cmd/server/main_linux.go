package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"animetracker/internal/cloud"
	"animetracker/internal/platform"
	"animetracker/internal/tracker"
)

func main() {
	syscall.Umask(0007)
	if err := runServer(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runServer() error {
	const dir = "/var/lib/animetracker"
	const downloads = "/srv/animetracker/downloads"
	const addr = "127.0.0.1:17891"
	if err := platform.OpenVault(dir); err != nil {
		return err
	}
	password, err := os.ReadFile(filepath.Join(os.Getenv("CREDENTIALS_DIRECTORY"), "login"))
	if err != nil || len(strings.TrimSpace(string(password))) < 20 {
		return errors.New("missing server login credential (minimum 20 characters)")
	}
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			return err
		}
	}
	bucket, err := cloud.FromEnv()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return tracker.ServeServer(ctx, tracker.ServerOptions{
		Address: addr, DataDir: dir, Password: strings.TrimSpace(string(password)),
		QB:    tracker.Settings{Address: "http://127.0.0.1:17892", User: "animetracker", Password: os.Getenv("TRACKER_QB_PASSWORD"), Root: downloads, Auth: "password"},
		Store: bucket, SpaceOK: func() bool { return platform.FreeSpace(downloads) >= 4<<30 },
	})
}
