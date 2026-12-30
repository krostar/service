package netservice

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/krostar/test"
)

func Test_ServeWithShutdownTimeout(t *testing.T) {
	var o serveOptions
	ServeWithShutdownTimeout(time.Second)(&o)
	test.Assert(t, o.shutdownTimeout == time.Second)
}

func Test_ServeWithServeErrorTransformer(t *testing.T) {
	t.Run("sets the transformer", func(t *testing.T) {
		var o serveOptions
		ServeWithServeErrorTransformer(func(err error) error {
			return err
		})(&o)
		test.Assert(t, o.serveErrorTransformer != nil)
		test.Assert(t, o.shutdownErrorTransformer == nil)
	})

	t.Run("transformers are chained", func(t *testing.T) {
		errIgnored, errKept := errors.New("ignored"), errors.New("kept")

		var (
			o        serveOptions
			received []error
		)

		ServeWithServeErrorTransformer(func(err error) error {
			if errors.Is(err, errIgnored) {
				return nil
			}

			return err
		})(&o)
		ServeWithServeErrorTransformer(func(err error) error {
			received = append(received, err)
			return fmt.Errorf("transformed: %w", err)
		})(&o)

		test.Assert(t, o.serveErrorTransformer(errIgnored) == nil)

		err := o.serveErrorTransformer(errKept)
		test.Assert(t, errors.Is(err, errKept) && strings.HasPrefix(err.Error(), "transformed: "))
		test.Assert(t, len(received) == 1 && received[0] == errKept)
	})
}

func Test_ServeWithShutdownErrorTransformer(t *testing.T) {
	var o serveOptions
	ServeWithShutdownErrorTransformer(func(err error) error {
		return err
	})(&o)
	test.Assert(t, o.serveErrorTransformer == nil)
	test.Assert(t, o.shutdownErrorTransformer != nil)
}
