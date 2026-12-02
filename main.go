// Command proxy is a lightweight HTTP/HTTPS forward proxy with Basic authentication.
package main

import (
	"context"
	"errors"
	"flag"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/charmbracelet/log"
)

const shutdownTimeout = 10 * time.Second

func main() {
	configFile := flag.String("config", "config.json", "path to the JSON configuration file")
	debug := flag.Bool("debug", false, "enable debug logging")
	flag.Parse()

	if *debug {
		log.SetLevel(log.DebugLevel)
	}

	if err := run(*configFile); err != nil {
		log.Fatal("Proxy stopped", "err", err)
	}
}

func run(configFile string) error {
	created, err := createDefaultConfigIfNotExist(configFile)
	if err != nil {
		return err
	}
	if created {
		log.Info("New configuration file created with default values", "filename", configFile)
	}

	config, err := loadConfig(configFile)
	if err != nil {
		return err
	}
	if config.usesDefaultCredentials() {
		log.Warn("Default credentials are in use: change them in the configuration file", "filename", configFile)
	}

	server := newServer(config)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Info("Start listening for requests", "port", config.Port)
		errCh <- server.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	log.Info("Shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func newServer(config Config) *http.Server {
	return &http.Server{
		Addr:              net.JoinHostPort("", config.Port),
		Handler:           basicAuth(config.Users, "proxy")(NewProxy()),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
}
