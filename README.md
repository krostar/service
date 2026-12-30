# Service

[![License](https://img.shields.io/badge/license-MIT-blue)](https://choosealicense.com/licenses/mit/)
![go.mod Go version](https://img.shields.io/github/go-mod/go-version/krostar/service?label=go)
[![GoDoc](https://img.shields.io/badge/godoc-reference-blue.svg)](https://pkg.go.dev/github.com/krostar/service)
[![Latest tag](https://img.shields.io/github/v/tag/krostar/service)](https://github.com/krostar/service/tags)

A robust Go library for managing long-running services and goroutines with graceful shutdown capabilities. Perfect for building microservices, HTTP servers, background workers, and any application that needs to coordinate multiple concurrent services.

## ✨ Features

- **🔄 Concurrent service management**: Run multiple services concurrently with automatic lifecycle coordination
- **🛑 Graceful shutdown**: Context-based cancellation with proper cleanup handling
- **⚡ Fail-fast behavior**: When one service fails, all services are gracefully stopped
- **🔧 Flexible configuration**: Extensive options for customizing service behavior
- **📊 Error aggregation**: Comprehensive error reporting with detailed context
- **🧪 Production ready**: Thoroughly tested with race condition detection

## 🚀 Quick Start

```bash
go get github.com/krostar/service
```

### Basic Service Runner

```go
package main

import (
    "context"
    "fmt"
    "log"
    "time"

    "github.com/krostar/service"
)

func main() {
  doSomethingFunc := func(ctx context.Context) error {
    ticker := time.NewTicker(time.Second)
    defer ticker.Stop()

    for {
      select {
      case <-ctx.Done():
        fmt.Println("Worker shutting down gracefully...")
        return nil
      case <-ticker.C:
        fmt.Println("Worker doing work...")
      }
    }
  }

  ctx := context.Background()
  worker1 := service.RunFunc(doSomethingFunc)
  worker2 := service.RunFunc(doSomethingFunc)

  if err := service.Run(ctx, worker1, worker2); err != nil {
    log.Fatalf("service failed: %v", err)
  }
}
```

### HTTP Server Example

```go
package main

import (
  "context"
  "fmt"
  "log"
  "net/http"
  "os/signal"
  "syscall"

  "github.com/krostar/service"
  netservice "github.com/krostar/service/net"
  httpservice "github.com/krostar/service/net/http"
)

func main() {
  // services are stopped gracefully when one of these signals is received
  ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
  defer cancel()

  apiHandler := func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, "ping") }

  mainServer := httpservice.ListenAndServe(
    http.HandlerFunc(apiHandler),
    netservice.ListenWithAddress("tcp", ":8080"),
  )

  metricsHandler := func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprintln(w, "42 requests") }

  metricsServer := httpservice.ListenAndServe(
    http.HandlerFunc(metricsHandler),
    netservice.ListenWithAddress("tcp", ":9090"),
  )

  if err := service.Run(ctx, mainServer, metricsServer); err != nil {
    log.Fatalf("services failed: %v", err)
  }
}
```

## 🏗️ Project layout

The service package is built around a few core concepts:

### Runner Interface

```go
type Runner interface {
  Run(ctx context.Context) error
}
```

Any type implementing this interface can be managed by the service runner. The `Run` method should:

- block until the context is canceled or an unrecoverable error occurs
- return `nil`, or the error of the context, when stopped due to context cancellation
- return a specific error only for unexpected failures

### Service Coordination

The `service.Run()` function coordinates multiple runners:

1. **Parallel execution**: all runners start concurrently in separate goroutines
2. **Fail-fast**: when any runner stops, all others are signaled to stop via context cancellation
3. **Graceful shutdown**: context cancellation allows services to clean up properly

`service.Run()` returns once all runners have stopped. Its error tells what happened:

```go
err := service.Run(ctx, worker, server)

switch {
case err == nil:
  // the context was canceled, and all runners stopped cleanly
case errors.Is(err, service.ErrRunnerPanic):
  // a runner panicked, the panic and its stack are part of the error
case errors.Is(err, service.ErrUnexpectedReturn):
  // a runner stopped on its own, with or without error
default:
  // a runner failed to stop cleanly after the context was canceled
}
```

The error of each runner is prefixed by its position, like `(runner 2) unexpected return`.

### Network Services

The `net` subpackages provide specialized utilities for network services:

- **`net`**: creation of listeners (keep-alive, TLS, systemd socket activation), and lifecycle of any server
  that has `Serve(net.Listener)` and `Shutdown(context.Context)` methods, with graceful shutdown
- **`net/http`**: HTTP servers with sensible defaults
- **`net/tls`**: TLS configurations following Mozilla's _modern_ and _intermediate_ recommendations

When the context is canceled the server is shut down gracefully, for 30 seconds by default.

```go
server := httpservice.ListenAndServe(
  handler,
  // listen on the socket provided by systemd if there is one, on the address otherwise
  netservice.ListenWithSystemdProvidedFileDescriptors(),
  netservice.ListenWithAddress("tcp", ":8443"),
  // serve HTTPS (and HTTP/2), with TLS 1.3 only
  httpservice.ServerWithModernTLSConfig("cert.pem", "key.pem"),
  // in-flight requests have 10 seconds to complete once the context is canceled
  netservice.ServeWithShutdownTimeout(10*time.Second),
)
```

## Contributing

This project uses Nix for development environment management, and Just to simplify commands / parameters:

```bash
# Enter development shell
nix develop

# Run all checks
just ci

# Format code
just fmt
```

## License

This project is under the MIT licence, please see the LICENSE file.
