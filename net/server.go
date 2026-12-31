// Package netservice provides utilities to run network servers as services:
// creation of listeners (with TLS, keep-alive and systemd socket activation
// support), and lifecycle management of the servers that use them, with
// graceful shutdown.
package netservice

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/krostar/service"
)

// Server defines the interface for network services that can be managed by this package.
//
// This interface is designed to work with servers that:
//   - accept connections through a net.Listener
//   - support graceful shutdown via context cancellation
//   - follow the "standard" Go server pattern
//
// *http.Server implements it, but its Serve method ignores its TLS configuration:
// use httpnetservice.Serve for it to be applied. Servers with a different way to stop
// (like *grpc.Server and its GracefulStop method) need a small adapter.
//
// Serve should:
//   - block until the server stops or encounters an error
//   - return when the listener is closed
//   - be safe to call Shutdown() concurrently with Serve()
//
// Shutdown should:
//   - initiate graceful shutdown of the server
//   - respect the provided context timeout
//   - return quickly if the server is already stopped
//   - be safe to call multiple times
type Server interface {
	Serve(listener net.Listener) error
	Shutdown(ctx context.Context) error
}

// Serve creates a service.Runner that manages the lifecycle of a network server.
//
// This function wraps a Server and net.Listener into a Runner that can be managed
// by the service package. It handles the complexity of graceful shutdown, error
// transformation, and proper resource cleanup.
//
// The returned Runner will:
//  1. start serving the server on the provided listener in a separate goroutine
//  2. monitor for context cancellation to initiate graceful shutdown
//  3. apply error transformations to distinguish expected vs unexpected errors
//  4. ensure the listener is closed when the server stops
//  5. respect shutdown timeouts to prevent hanging
//
// Shutdown Process: when the context is canceled:
//  1. server.Shutdown() is called with a timeout context
//  2. if shutdown fails (because it timed out for example), the server is considered
//     failed: it is closed if it has a Close method (*http.Server has one, which closes
//     the connections still open), and the listener is closed for it to stop serving
//  3. the function waits for the server to stop serving
//  4. the listener is closed to free system resources
//
// Errors are categorized as:
//   - expected: Transformed by ServeErrorTransformer (e.g., http.ErrServerClosed -> nil)
//   - unexpected: Server stopped without context cancellation, failures during graceful shutdown process
//
// Configuration Options:
//   - ServeWithShutdownTimeout: Set maximum time to wait for graceful shutdown (30 seconds by default)
//   - ServeWithServeErrorTransformer: Transform serving errors (e.g., ignore expected errors)
//   - ServeWithShutdownErrorTransformer: Transform shutdown errors
//
// The returned Runner is safe to use concurrently with other Runners in service.Run().
// However, the same Runner instance should not be used in multiple service.Run() calls.
func Serve(server Server, listener net.Listener, opts ...ServeOption) service.RunFunc {
	return func(ctx context.Context) error {
		o := serveOptions{
			shutdownTimeout:          time.Second * 30,                     // 30 seconds for graceful shutdown
			serveErrorTransformer:    func(err error) error { return err }, // pass through all errors
			shutdownErrorTransformer: func(err error) error { return err }, // pass through all errors
		}
		for _, opt := range opts {
			opt(&o)
		}

		// channel to receive the error from the serving goroutine
		// it is buffered for the goroutine to never be blocked while sending its only value
		cerr := make(chan error, 1)

		go func() { // server goroutine
			defer listener.Close() //nolint:errcheck // listener probably will complain, we don't care

			// start serving - this should block until server stops
			if err := server.Serve(listener); err != nil {
				// transform the error according to user configuration
				cerr <- o.serveErrorTransformer(fmt.Errorf("unable to serve listener: %w", err))
				return
			}

			cerr <- nil
		}()

		select {
		case err := <-cerr: // server stopped unexpectedly (without context cancellation)
			// even if err is nil, this indicates the server exited prematurely
			// which is typically not expected for long-running services
			if err == nil {
				return errors.New("server stopped serving abruptly")
			}

			return fmt.Errorf("server stopped serving abruptly: %w", err)

		case <-ctx.Done(): // context was canceled - initiate graceful shutdown
			// create a separate context for shutdown to prevent inheritance of cancellation
			// this gives the server time to shut down gracefully even if the original context is canceled
			shutdownCtx := context.Background()
			if o.shutdownTimeout > 0 {
				var cancel context.CancelFunc

				shutdownCtx, cancel = context.WithTimeout(context.Background(), o.shutdownTimeout)
				defer cancel()
			}

			if err := server.Shutdown(shutdownCtx); err != nil { //nolint:contextcheck // we don't want to provide the function's context to give some time to the server to gracefully shut down
				// shutdown failed - combine the shutdown error with any serving error
				shutdownErr := o.shutdownErrorTransformer(fmt.Errorf("unable to shut server down: %w", err))

				// the server may still be serving: it is closed if it can be (like *http.Server, which
				// also closes the connections still open), and without listener it can only stop
				if closer, ok := server.(io.Closer); ok {
					_ = closer.Close() //nolint:errcheck // we already report the shutdown error
				}

				_ = listener.Close() //nolint:errcheck // the listener may already be closed by the server

				servingErr := <-cerr // wait for serving goroutine to finish

				return errors.Join(shutdownErr, servingErr)
			}

			return <-cerr
		}
	}
}
