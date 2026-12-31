package httpnetservice

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/krostar/test"
	"golang.org/x/sync/errgroup"

	netservice "github.com/krostar/service/net"
)

func Test_NewServer(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		called := false
		srv, err := NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			called = true
		}))
		test.Assert(t, err == nil)
		test.Assert(t, srv.Handler != nil)
		test.Assert(t, srv.ReadTimeout > 0)
		test.Assert(t, srv.MaxHeaderBytes > 1024)

		srv.Handler.ServeHTTP(nil, nil)
		test.Assert(t, called)
	})

	t.Run("ko", func(t *testing.T) {
		anError := errors.New("boom")
		_, err := NewServer(nil, func(*http.Server) error { return anError })
		test.Assert(t, err != nil && errors.Is(err, anError) && strings.Contains(err.Error(), "unable to apply server option"))
	})
}

func Test_Serve(t *testing.T) {
	t.Run("requests are served until the context is canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())

		l, err := netservice.NewListener(netservice.ListenWithAddress("tcp", "localhost:0"))
		test.Require(t, err == nil && l != nil)
		addr := l.Addr().String()

		var wg errgroup.Group
		wg.Go(func() error {
			srv := &http.Server{Handler: http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
				rw.WriteHeader(http.StatusTeapot)
			})}
			return Serve(srv, l)(ctx)
		})

		client := &http.Client{Timeout: time.Millisecond * 500}
		resp, err := client.Get("http://" + addr)
		test.Require(t, err == nil && resp != nil)
		test.Assert(t, resp.StatusCode == http.StatusTeapot)

		cancel()
		test.Assert(t, wg.Wait() == nil)
	})

	t.Run("provided transformers are not called for normal errors", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		l, err := netservice.NewListener(netservice.ListenWithAddress("tcp", "localhost:0"))
		test.Require(t, err == nil && l != nil)

		called := false
		err = Serve(new(http.Server), l, netservice.ServeWithServeErrorTransformer(func(err error) error {
			called = true
			return err
		}))(ctx)
		test.Assert(t, err == nil && !called)
	})

	t.Run("provided transformers are called for other errors", func(t *testing.T) {
		l, err := netservice.NewListener(netservice.ListenWithAddress("tcp", "localhost:0"))
		test.Require(t, err == nil && l != nil)
		test.Require(t, l.Close() == nil) // the server is not able to serve on a closed listener

		anError := errors.New("boom")
		err = Serve(new(http.Server), l, netservice.ServeWithServeErrorTransformer(func(error) error {
			return anError
		}))(t.Context())
		test.Assert(t, errors.Is(err, anError))
	})

	t.Run("server with a tls configuration", func(t *testing.T) {
		rootCAPEM, err := os.ReadFile("../tls/testdata/ca.crt")
		test.Require(t, err == nil)

		rootCAs := x509.NewCertPool()
		test.Require(t, rootCAs.AppendCertsFromPEM(rootCAPEM))

		http1Only := new(http.Protocols)
		http1Only.SetHTTP1(true)

		for name, tt := range map[string]struct {
			protocols          *http.Protocols
			expectedProtoMajor int
		}{
			"http/2 is used by default":              {expectedProtoMajor: 2},
			"http/1.1 is used if http/2 is disabled": {protocols: http1Only, expectedProtoMajor: 1},
		} {
			t.Run(name, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())

				l, err := netservice.NewListener(netservice.ListenWithAddress("tcp", "localhost:0"))
				test.Require(t, err == nil && l != nil)
				addr := l.Addr().String()

				srv, err := NewServer(
					http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
						if r.TLS == nil || r.ProtoMajor != tt.expectedProtoMajor {
							rw.WriteHeader(http.StatusBadRequest)
							return
						}

						rw.WriteHeader(http.StatusTeapot)
					}),
					ServerWithModernTLSConfig("../tls/testdata/cert.crt", "../tls/testdata/cert.key"),
				)
				test.Require(t, err == nil)

				srv.Protocols = tt.protocols
				nextProtos := slices.Clone(srv.TLSConfig.NextProtos)

				var wg errgroup.Group
				wg.Go(func() error { return Serve(srv, l)(ctx) })

				client := &http.Client{
					Timeout: time.Millisecond * 500,
					Transport: &http.Transport{
						ForceAttemptHTTP2: true,
						TLSClientConfig:   &tls.Config{RootCAs: rootCAs, ServerName: "foo.bar", MinVersion: tls.VersionTLS13},
					},
				}

				t.Run("requests over tls are served", func(t *testing.T) {
					resp, err := client.Get("https://" + addr)
					test.Require(t, err == nil && resp != nil, "%v", err)
					test.Assert(t, resp.StatusCode == http.StatusTeapot)
					test.Assert(t, resp.Body.Close() == nil)
				})

				t.Run("requests in clear are not served", func(t *testing.T) {
					resp, err := client.Get("http://" + addr)
					test.Require(t, err == nil && resp != nil, "%v", err)
					test.Assert(t, resp.StatusCode == http.StatusBadRequest)
					test.Assert(t, resp.Body.Close() == nil)
				})

				client.CloseIdleConnections()
				cancel()
				test.Assert(t, wg.Wait() == nil)

				test.Assert(t, slices.Equal(srv.TLSConfig.NextProtos, nextProtos), "the tls configuration of the server should not be modified")
			})
		}
	})
}

func Test_ListenAndServe(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())

		var wg errgroup.Group
		wg.Go(func() error {
			return ListenAndServe(
				http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(http.StatusTeapot) }),
				netservice.ListenWithAddress("tcp", "localhost:0"),
				netservice.ServeWithShutdownTimeout(time.Second),
				ServerWithModernTLSConfig("../tls/testdata/cert.crt", "../tls/testdata/cert.key"),
			)(ctx)
		})

		time.Sleep(time.Millisecond * 100)
		cancel()

		test.Assert(t, wg.Wait() == nil)
	})

	t.Run("ko", func(t *testing.T) {
		t.Run("invalid option type", func(t *testing.T) {
			cpanic := make(chan string, 1)

			go func() {
				defer func() {
					if r := recover(); r != nil {
						cpanic <- r.(string)
					} else {
						cpanic <- ""
					}
				}()

				_ = ListenAndServe(
					http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(http.StatusTeapot) }),
					42,
				)(t.Context())
			}()

			test.Assert(t, strings.Contains(<-cpanic, "unknown option type"))
		})

		t.Run("unable to create server", func(t *testing.T) {
			anError := errors.New("boom")

			err := ListenAndServe(
				http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(http.StatusTeapot) }),
				ServerOption(func(*http.Server) error { return anError }),
			)(t.Context())

			test.Assert(t, err != nil && errors.Is(err, anError))
		})

		t.Run("unable to create listener", func(t *testing.T) {
			l, err := netservice.NewListener(netservice.ListenWithAddress("tcp", "localhost:0"))
			test.Require(t, err == nil && l != nil)

			err = ListenAndServe(
				http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(http.StatusTeapot) }),
				netservice.ListenWithAddress(l.Addr().Network(), l.Addr().String()),
			)(t.Context())
			test.Assert(t, err != nil && strings.Contains(err.Error(), "unable to listen"))
		})
	})
}
