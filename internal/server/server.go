package server

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/us/deploq/internal/config"
	"github.com/us/deploq/internal/deploy"
)

// Server is the deploq HTTP server.
type Server struct {
	cfg        *config.Config
	deployer   *deploy.Deployer
	httpServer *http.Server
	bigBodies  chan struct{} // one slot for each big request that is read, see bigBody
}

// New creates a new Server.
func New(cfg *config.Config, deployer *deploy.Deployer) *Server {
	s := &Server{
		cfg:       cfg,
		deployer:  deployer,
		bigBodies: make(chan struct{}, 2),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /webhook/{project}", s.handleWebhook)
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /status/{project}", s.handleStatus)

	s.httpServer = &http.Server{
		Addr:              cfg.Listen,
		Handler:           mux,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
	}

	return s
}

// ListenAndServe serves until SIGINT or SIGTERM. Then no new deploy starts, and it
// returns when the running ones have ended. A second signal ends them, a third one
// ends deploq itself.
func (s *Server) ListenAndServe() error {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signals)

	errCh := make(chan error, 1)
	go func() {
		errCh <- s.httpServer.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err != http.ErrServerClosed {
			return err
		}
	case <-signals:
		slog.Info("stopping: no new deploy starts, waiting for the running ones (a second signal ends them)")
		s.deployer.Stop()
		go func() {
			<-signals
			signal.Stop(signals)
			slog.Warn("second signal: ending the running deploys")
			s.deployer.Cancel()
		}()

		// The server goes last, so that the status can be read during the wait.
		deployCtx, deployCancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer deployCancel()
		if err := s.deployer.Wait(deployCtx); err != nil {
			slog.Warn("not all deploys completed during shutdown", "error", err)
		}

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := s.httpServer.Shutdown(shutdownCtx); err != nil {
			slog.Error("server shutdown error", "error", err)
		}
		slog.Info("shutdown complete")
	}

	return nil
}
