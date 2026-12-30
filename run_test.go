package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/krostar/test"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func Test_RunFunc(t *testing.T) {
	called := false
	test.Require(t, RunFunc(func(context.Context) error {
		called = true
		return nil
	}).Run(t.Context()) == nil)
	test.Assert(t, called)
}

func Test_Run(t *testing.T) {
	t.Run("runner ok", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		go func() {
			time.Sleep(time.Millisecond * 100)
			cancel()
		}()

		test.Assert(t, Run(ctx,
			RunFunc(func(ctx context.Context) error {
				test.Assert(t, ctx.Err() == nil)
				<-ctx.Done()
				return nil
			}),
			RunFunc(func(ctx context.Context) error {
				test.Assert(t, ctx.Err() == nil)
				<-ctx.Done()
				return nil
			}),
		) == nil)
	})

	t.Run("one runner stopping unexpectedly", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		err := Run(ctx,
			RunFunc(func(ctx context.Context) error {
				<-ctx.Done()
				return nil
			}),
			RunFunc(func(context.Context) error {
				return nil
			}),
		)
		test.Assert(t, err != nil && errors.Is(err, ErrUnexpectedReturn) && strings.Contains(err.Error(), "runner 2"))
	})

	t.Run("one runner failing unexpectedly", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		runErr := errors.New("boom")

		err := Run(ctx,
			RunFunc(func(ctx context.Context) error {
				<-ctx.Done()
				return nil
			}),
			RunFunc(func(context.Context) error {
				return runErr
			}),
		)
		test.Assert(t, err != nil && errors.Is(err, ErrUnexpectedReturn) && errors.Is(err, runErr) && strings.Contains(err.Error(), "runner 2"))
	})

	t.Run("one runner failing after stop", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		go func() {
			time.Sleep(time.Millisecond * 100)
			cancel()
		}()

		runErr := errors.New("boom")

		err := Run(ctx,
			RunFunc(func(ctx context.Context) error {
				<-ctx.Done()
				return runErr
			}),
			RunFunc(func(ctx context.Context) error {
				<-ctx.Done()
				return nil
			}),
		)
		test.Assert(t, err != nil && errors.Is(err, runErr) && strings.Contains(err.Error(), "runner 1"))
	})

	t.Run("multiple runner failing after stop", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		go func() {
			time.Sleep(time.Millisecond * 100)
			cancel()
		}()

		runErr1 := errors.New("boom")
		runErr2 := errors.New("papam")

		err := Run(ctx,
			RunFunc(func(ctx context.Context) error {
				<-ctx.Done()
				return runErr1
			}),
			RunFunc(func(ctx context.Context) error {
				<-ctx.Done()
				return runErr2
			}),
		)
		test.Assert(t, err != nil && errors.Is(err, runErr1) && errors.Is(err, runErr2))
	})

	t.Run("runners returning the reason why the context is done", func(t *testing.T) {
		t.Run("deadline exceeded", func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond*100)
			defer cancel()

			test.Assert(t, Run(ctx, RunFunc(func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			})) == nil)
		})

		t.Run("cause", func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(t.Context())
			cancel(errors.New("maintenance"))

			test.Assert(t, Run(ctx, RunFunc(func(ctx context.Context) error {
				<-ctx.Done()
				return context.Cause(ctx)
			})) == nil)
		})
	})

	t.Run("one runner panicking", func(t *testing.T) {
		t.Run("with an error", func(t *testing.T) {
			panicErr := errors.New("boom")

			err := Run(t.Context(),
				RunFunc(func(ctx context.Context) error {
					<-ctx.Done()
					return nil
				}),
				RunFunc(func(context.Context) error {
					panic(panicErr)
				}),
			)
			test.Assert(t, errors.Is(err, ErrUnexpectedReturn) && errors.Is(err, ErrRunnerPanic) && errors.Is(err, panicErr))
			test.Assert(t, err != nil && strings.Contains(err.Error(), "runner 2") && strings.Contains(err.Error(), "goroutine "))
		})

		t.Run("with something else", func(t *testing.T) {
			err := Run(t.Context(), RunFunc(func(context.Context) error {
				panic("boom")
			}))
			test.Assert(t, errors.Is(err, ErrRunnerPanic))
			test.Assert(t, err != nil && strings.Contains(err.Error(), "panic: boom"))
		})
	})
}

func Test_runnerError(t *testing.T) {
	anError := errors.New("boom")
	err := runnerError(0, anError)

	test.Assert(t, err != nil && errors.Is(err, anError) && strings.Contains(err.Error(), "(runner 1) boom"))
}
