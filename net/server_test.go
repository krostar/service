package netservice

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/krostar/test"
	"golang.org/x/sync/errgroup"
)

func Test_Serve(t *testing.T) {
	client := &http.Client{Timeout: time.Millisecond * 500}

	t.Run("ok", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())

		l, err := NewListener(ListenWithAddress("tcp", "localhost:0"))
		test.Assert(t, err == nil)

		addr := l.Addr().String()

		var wg errgroup.Group
		wg.Go(func() error {
			srv := newServer(func(rw http.ResponseWriter, _ *http.Request) {
				rw.WriteHeader(http.StatusTeapot)
			})
			return Serve(srv, l, ServeWithServeErrorTransformer(func(err error) error {
				if errors.Is(err, http.ErrServerClosed) {
					return nil
				}
				return err
			}))(ctx)
		})

		resp, err := client.Get("http://" + addr)
		test.Assert(t, err == nil)
		test.Assert(t, resp.StatusCode == http.StatusTeapot)

		cancel()
		test.Assert(t, wg.Wait() == nil)
	})

	t.Run("unable to serve", func(t *testing.T) {
		ctx := t.Context()

		srv := newServer(func(rw http.ResponseWriter, _ *http.Request) {
			rw.WriteHeader(http.StatusTeapot)
		})

		l, err := NewListener(ListenWithAddress("tcp", "localhost:0"))
		test.Assert(t, err == nil)

		err = Serve(srv, listenerFail{Listener: l})(ctx)
		test.Assert(t, err != nil && strings.Contains(err.Error(), "unable to serve listener"))
	})

	t.Run("server stops serving without error", func(t *testing.T) {
		l, err := NewListener(ListenWithAddress("tcp", "localhost:0"))
		test.Require(t, err == nil)

		err = Serve(fakeServer{serve: func(net.Listener) error { return nil }}, l)(t.Context())
		test.Assert(t, err != nil && err.Error() == "server stopped serving abruptly")
	})

	t.Run("server still serving after a failed shutdown is forced to stop", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		l, err := NewListener(ListenWithAddress("tcp", "localhost:0"))
		test.Require(t, err == nil)

		err = Serve(fakeServer{
			serve: func(l net.Listener) error {
				_, errAccept := l.Accept()
				return errAccept
			},
			shutdown: func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			},
		}, l, ServeWithShutdownTimeout(time.Millisecond*100))(ctx)
		test.Assert(t, err != nil && errors.Is(err, context.DeadlineExceeded))
		test.Assert(t, err != nil && strings.Contains(err.Error(), "unable to shut server down"))
		test.Assert(t, err != nil && strings.Contains(err.Error(), "unable to serve listener"))
	})

	t.Run("unable to shutdown", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())

		srv := newServer(func(_ http.ResponseWriter, r *http.Request) {
			cancel()

			reqCtx, cancelReqCtx := context.WithTimeout(r.Context(), time.Minute)
			defer cancelReqCtx()

			<-reqCtx.Done()
		})

		l, err := NewListener(ListenWithAddress("tcp", "localhost:0"))
		test.Assert(t, err == nil)

		serverErr := make(chan error)
		go func() {
			serverErr <- Serve(srv, l, ServeWithShutdownTimeout(time.Millisecond*100))(ctx)
		}()

		reqErr := make(chan error)
		go func() {
			_, err := client.Get("http://" + l.Addr().String())
			reqErr <- err
		}()

		test.Assert(t, func() bool {
			err := <-reqErr
			// the connection is closed by the server, way before the timeout of the client or the end of the handler
			return err != nil && !errors.Is(err, context.DeadlineExceeded)
		}())
		test.Assert(t, func() bool {
			err := <-serverErr
			return err != nil && strings.Contains(err.Error(), "unable to shut server down")
		}())
	})
}

type fakeServer struct {
	serve    func(net.Listener) error
	shutdown func(context.Context) error
}

func (s fakeServer) Serve(l net.Listener) error         { return s.serve(l) }
func (s fakeServer) Shutdown(ctx context.Context) error { return s.shutdown(ctx) }

type listenerFail struct {
	net.Listener
}

func (listenerFail) Accept() (net.Conn, error) { return nil, errors.New("boom") }

func newServer(handler http.HandlerFunc) Server {
	return &http.Server{Handler: handler}
}
