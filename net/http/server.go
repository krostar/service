// Package httpnetservice provides HTTP-specific utilities for the service library.
//
// This package extends the core netservice package with HTTP server management,
// providing simplified APIs for creating and managing HTTP services with proper
// lifecycle management and graceful shutdown capabilities.
//
// Key Features:
//   - Simplified HTTP server creation with sensible defaults
//   - Automatic error transformation for expected HTTP errors
//   - Integration with the service.Runner interface
//   - Support for all netservice configuration options
//   - Graceful shutdown with configurable timeouts
//   - TLS support through netservice integration
//
// Servers are configured with ServerOption functions (error logging, TLS
// configuration with security presets or a custom configuration).
//
// Error Handling: this package automatically handles common HTTP server errors:
//   - http.ErrServerClosed is ignored during graceful shutdown
//   - other errors are propagated as service failures
//   - custom error transformation can be applied via ServeOptions
package httpnetservice

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"time"

	"github.com/krostar/service"
	netservice "github.com/krostar/service/net"
)

// NewServer creates a new server with sensible default values, customizable through options.
func NewServer(handler http.Handler, opts ...ServerOption) (*http.Server, error) {
	server := &http.Server{
		Handler:                      handler,
		DisableGeneralOptionsHandler: true,
		ReadTimeout:                  5 * time.Second,
		IdleTimeout:                  3 * time.Minute,
		MaxHeaderBytes:               1 << 13, // 8ko
	}

	for _, opt := range opts {
		if err := opt(server); err != nil {
			return nil, fmt.Errorf("unable to apply server option: %w", err)
		}
	}

	return server, nil
}

// Serve is the equivalent of calling netservice.Serve with the server error transformer
// configured to skip normal errors returned by the http server.
//
// If the server has a TLS configuration, connections are served over TLS like
// http.Server.ServeTLS does (with HTTP/2, unless the server disables it): the
// listener must not already handle TLS, and the configuration must provide certificates.
//
// Transformers provided with netservice.ServeWithServeErrorTransformer are called
// for the errors that are not skipped.
func Serve(server *http.Server, listener net.Listener, opts ...netservice.ServeOption) service.RunFunc {
	opts = slices.Concat([]netservice.ServeOption{
		netservice.ServeWithServeErrorTransformer(func(err error) error {
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}

			return err
		}),
	}, opts)

	if server.TLSConfig != nil {
		return netservice.Serve(tlsServer{server}, listener, opts...)
	}

	return netservice.Serve(server, listener, opts...)
}

// ListenAndServe creates a new server, and a listener, and serves the handler on it.
//
// It accepts ServerOption, netservice.ListenOption and netservice.ServeOption, and
// panics if something else is provided. The server and the listener are created
// when the returned function is called.
//
// To serve over TLS, configure it on the server (ServerWithModernTLSConfig for example)
// or on the listener (netservice.ListenWithModernTLSConfig for example), not on both:
// only the former enables HTTP/2.
func ListenAndServe(handler http.Handler, opts ...ListenAndServeOption) service.RunFunc {
	var (
		sropts []ServerOption
		lopts  []netservice.ListenOption
		sopts  []netservice.ServeOption
	)
	for _, opt := range opts {
		switch o := opt.(type) {
		case ServerOption:
			sropts = append(sropts, o)
		case netservice.ListenOption:
			lopts = append(lopts, o)
		case netservice.ServeOption:
			sopts = append(sopts, o)
		default:
			panic(fmt.Sprintf("unknown option type %T", opt))
		}
	}

	return func(ctx context.Context) error {
		server, err := NewServer(handler, sropts...)
		if err != nil {
			return err
		}

		listener, err := netservice.NewListener(slices.Concat([]netservice.ListenOption{netservice.ListenWithContext(ctx)}, lopts)...)
		if err != nil {
			return err
		}

		return Serve(server, listener, sopts...)(ctx)
	}
}

// tlsServer makes netservice.Serve serve connections over TLS: http.Server.Serve does
// not use the TLS configuration of the server, only http.Server.ServeTLS does.
type tlsServer struct{ *http.Server }

func (s tlsServer) Serve(listener net.Listener) error {
	return s.ServeTLS(listener, "", "")
}
