package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/divijg19/pulse/internal/server"
	"github.com/divijg19/pulse/internal/tui"
	"github.com/divijg19/pulse/internal/version"
)

//go:embed static/*
var staticFiles embed.FS

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "pulse:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return tui.Run()
	}

	switch args[0] {
	case "tui":
		return tui.Run()
	case "web":
		return runWeb(args[1:])
	case "version", "-v", "--version":
		fmt.Printf("pulse %s (%s)\n", version.Version, version.Commit)
		return nil
	case "help", "-h", "--help":
		printUsage(os.Stdout)
		return nil
	default:
		printUsage(os.Stderr)
		return fmt.Errorf("unknown command: %s", args[0])
	}
}

func runWeb(args []string) error {
	flags := flag.NewFlagSet("web", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	addr := flags.String("addr", server.DefaultAddr, "listen address")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printWebUsage(os.Stdout, *addr)
			return nil
		}
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unknown web option: %s", flags.Arg(0))
	}
	if *addr == "" {
		return errors.New("--addr cannot be empty")
	}

	subFS, err := fs.Sub(staticFiles, "static")
	if err != nil {
		return fmt.Errorf("load embedded static files: %w", err)
	}

	// Bind first so the announced URL always matches the real listener,
	// including when --addr asks for an ephemeral port (:0).
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", *addr, err)
	}

	fmt.Printf("Pulse WebUI running at %s\n", displayURL(listener.Addr().String()))

	srv := server.New(server.Options{Addr: *addr, StaticFS: subFS})
	return serveUntilSignal(srv, listener)
}

// serveUntilSignal serves until the listener fails or an interrupt/termination
// signal arrives, then shuts the server down gracefully.
func serveUntilSignal(srv *http.Server, listener net.Listener) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(listener) }()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		<-errCh
		return nil
	}
}

func displayURL(addr string) string {
	if strings.HasPrefix(addr, "http://") || strings.HasPrefix(addr, "https://") {
		return addr
	}

	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	switch host {
	case "", "0.0.0.0", "::":
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `Pulse %s

Usage:
  pulse                 Start the canonical terminal UI
  pulse tui             Start the canonical terminal UI
  pulse web [--addr :8080]
                        Start the browser WebUI
  pulse version         Show version information
  pulse help            Show this help
`, version.Version)
}

func printWebUsage(w io.Writer, addr string) {
	fmt.Fprintf(w, `Start the browser WebUI.

Usage:
  pulse web [--addr %s]

Options:
  --addr string   listen address (default %q)
`, addr, server.DefaultAddr)
}
