package app

import (
	"context"
	"errors"
	"net"
	"net/http"
)

func (a *App) Run(ctx context.Context) error {
	listener, err := net.Listen("tcp", a.server.Addr)
	if err != nil {
		a.pool.Close()
		return errors.New("cannot listen on configured HTTP address")
	}
	return a.Serve(ctx, listener)
}

// Serve takes ownership of listener and closes the pool on exit, just like Run.
// An App is started once, using either Run or Serve.
func (a *App) Serve(ctx context.Context, listener net.Listener) error {
	defer a.pool.Close()
	finished := make(chan error, 1)
	go func() { finished <- a.server.Serve(listener) }()
	a.logger.Info("http server started", "address", listener.Addr().String())
	select {
	case err := <-finished:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return errors.New("http server stopped unexpectedly")
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), a.config.ShutdownTimeout)
		defer cancel()
		if err := a.server.Shutdown(shutdown); err != nil {
			_ = a.server.Close()
			<-finished
			return errors.New("http graceful shutdown timed out")
		}
		<-finished
		a.logger.Info("http server stopped")
		return nil
	}
}
