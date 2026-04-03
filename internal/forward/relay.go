package forward

import (
	"io"
	"net"
	"sync"
)

// Relay performs bidirectional data forwarding between two net.Conn values.
// It uses io.Copy in both directions and closes both connections when either
// direction finishes. EOF errors are treated as normal connection closure.
func Relay(a, b net.Conn) error {
	errs := make(chan error, 2)
	var once sync.Once

	closeBoth := func() {
		_ = a.Close()
		_ = b.Close()
	}

	pipe := func(dst, src net.Conn) {
		_, err := io.Copy(dst, src)
		once.Do(closeBoth)
		errs <- err
	}

	go pipe(a, b)
	go pipe(b, a)

	// NOTE: io.Copy returns io.EOF when the source closes cleanly.
	// With net.Pipe, we may also get io.ErrClosedPipe. We wait for
	// both directions to finish, ignoring these expected errors.
	// Only return unexpected non-EOF errors immediately.
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil && err != io.EOF && err != io.ErrClosedPipe {
			return err
		}
	}

	return nil
}
