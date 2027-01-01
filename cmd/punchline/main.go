// Command punchline is Punchline: keyboard-triggered webcam zoom
// from the tray. This file only wires the packages together.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/thescottbot/punchline/internal/app"
	"github.com/thescottbot/punchline/internal/desktop"
	"github.com/thescottbot/punchline/internal/eventlog"
	"github.com/thescottbot/punchline/internal/product"
	"github.com/thescottbot/punchline/internal/settings"
)

var version = "dev"

func main() {
	askToQuit := flag.Bool("quit", false, "ask the running instance to quit, then exit")
	loginStatus := flag.Bool("login-status", false, "print whether Punchline starts at login, then exit")
	flag.Parse()
	if *askToQuit {
		if !desktop.RequestQuit() {
			os.Exit(1)
		}
		return
	}

	if *loginStatus {
		status, err := desktop.LoginStatus()
		if err != nil {
			fmt.Fprintln(os.Stderr, product.ExeName+":", err)
			os.Exit(1)
		}
		fmt.Println(status)
		return
	}

	dir, err := settings.Dir()
	if err != nil {
		fatal(err)
	}
	logFile, err := eventlog.Open(filepath.Join(dir, product.ExeName+".log"), eventlog.DefaultMax)
	if err != nil {
		fatal(err)
	}
	defer logFile.Close()
	logger := log.New(logFile, "", log.LstdFlags|log.Lmicroseconds)

	shell, err := desktop.New(desktop.Config{Logger: logger, SettingsDir: dir})
	if errors.Is(err, desktop.ErrAlreadyRunning) {
		logger.Printf("second launch: already running")
		return
	}
	if err != nil {
		logger.Printf("desktop: %v", err)
		fatal(err)
	}
	logger.Printf("%s %s starting", product.DisplayName, version)

	path := filepath.Join(dir, settings.FileName)
	loaded, problems, err := settings.Load(path)
	if err != nil {
		problems = append(problems, "could not read settings: "+err.Error())
	}
	for _, problem := range problems {
		logger.Printf("settings: %s", problem)
	}

	core := app.New(app.Options{
		Adapters:     adapters(),
		Registrar:    shell.Registrar(),
		Store:        settings.FileStore(path),
		Settings:     loaded,
		Logger:       logger,
		OnChange:     shell.Changed,
		PollInterval: 10 * time.Second,
		Unsupported:  unsupportedCameras,
	})
	if err := shell.RunUntilQuit(core, problems); err != nil {
		logger.Printf("desktop: %v", err)
		fatal(err)
	}
	logger.Printf("exited")
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, product.ExeName+":", err)
	desktop.ReportStartFailure(err) // at login or from Finder nobody sees stderr
	os.Exit(1)
}
