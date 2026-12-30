package httpnetservice

import (
	"crypto/tls"
	"fmt"
	"log/slog"
	"net/http"

	tlsnetservice "github.com/krostar/service/net/tls"
)

// ListenAndServeOption represents configuration options for HTTP ListenAndServe operations.
//
// This type allows the ListenAndServe function to accept a mix of different option types:
//   - ServerOption: configure HTTP server behavior (TLS, logging)
//   - netservice.ListenOption: configure listener creation (address, TLS, keep-alive)
//   - netservice.ServeOption: configure server lifecycle (shutdown timeout, error handling)
//
// Type safety: while this uses any (interface{}) for flexibility, the implementation performs
// runtime type checking to ensure only valid option types are accepted. Invalid
// types will cause a panic with a descriptive error message.
type ListenAndServeOption any

// ServerOption defines a function that configures an HTTP server.
//
// ServerOptions follow the functional options pattern, allowing flexible and
// extensible configuration of HTTP servers. Each option can modify specific
// aspects of the server configuration and can return an error if the
// configuration is invalid.
type ServerOption func(*http.Server) error

// ServerWithErrorLogger configures HTTP server error logging using structured logging.
//
// This option integrates the HTTP server's error logging with Go's structured
// logging (slog) framework, providing consistent log formatting and better
// observability for server errors.
//
// The HTTP server will log errors at the ERROR level using the provided slog.Logger:
//   - connection errors and timeouts
//   - TLS handshake failures
//   - protocol violations
//   - internal server errors
//
// If no error logger is configured, the HTTP server uses Go's default
// log package, which may not integrate well with your application's
// logging strategy.
func ServerWithErrorLogger(logger *slog.Logger) ServerOption {
	return func(server *http.Server) error {
		server.ErrorLog = slog.NewLogLogger(logger.Handler(), slog.LevelError)
		return nil
	}
}

// ServerWithModernTLSConfig configures the HTTP server with modern TLS security settings.
//
// The server serves HTTPS (with HTTP/2 support), with the configuration created by
// tlsnetservice.ModernConfig: TLS 1.3 only, which prioritizes security over
// compatibility. See its documentation for details, and for the parameters.
//
// For broader compatibility, use ServerWithIntermediateTLSConfig instead.
//
// Based on Mozilla's Server Side TLS recommendations:
// https://wiki.mozilla.org/Security/Server_Side_TLS
func ServerWithModernTLSConfig(certFile, keyFile string, customizeFunc ...func(*tls.Config)) ServerOption {
	return func(srv *http.Server) error {
		cfg, err := tlsnetservice.ModernConfig(certFile, keyFile, customizeFunc...)
		if err != nil {
			return fmt.Errorf("unable to create modern tls config: %w", err)
		}
		return ServerWithTLSConfig(cfg)(srv)
	}
}

// ServerWithIntermediateTLSConfig configures the HTTP server with intermediate TLS security settings.
//
// The server serves HTTPS (with HTTP/2 support), with the configuration created by
// tlsnetservice.IntermediateConfig: TLS 1.2+, which balances security and
// compatibility. See its documentation for details, and for the parameters.
//
// For maximum security with modern clients only, use ServerWithModernTLSConfig instead.
//
// Based on Mozilla's Server Side TLS recommendations:
// https://wiki.mozilla.org/Security/Server_Side_TLS
func ServerWithIntermediateTLSConfig(certFile, keyFile string, customizeFunc ...func(*tls.Config)) ServerOption {
	return func(srv *http.Server) error {
		cfg, err := tlsnetservice.IntermediateConfig(certFile, keyFile, customizeFunc...)
		if err != nil {
			return fmt.Errorf("unable to create intermediate tls config: %w", err)
		}
		return ServerWithTLSConfig(cfg)(srv)
	}
}

// ServerWithTLSConfig sets a custom TLS configuration for the HTTP server.
//
// This option allows you to provide a fully customized tls.Config for maximum
// control over TLS behavior. Use this when the predefined Modern or Intermediate
// configurations don't meet your specific security or compatibility requirements.
//
// A server with a TLS configuration serves HTTPS (with HTTP/2 support) when it is
// served by this package: the listener must not already handle TLS.
//
// The provided tls.Config is used as-is without validation. Ensure:
//   - at least one certificate is configured or GetCertificate is set
//   - TLS version ranges are sensible (MinVersion <= MaxVersion)
//   - cipher suites are appropriate for your security requirements
//   - client authentication settings match your application needs
func ServerWithTLSConfig(cfg *tls.Config) ServerOption {
	return func(srv *http.Server) error {
		srv.TLSConfig = cfg
		return nil
	}
}
