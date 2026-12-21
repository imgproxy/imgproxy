package integration_test

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/imgproxy/imgproxy/v4/testutil/servertest"
)

type HealthTestSuite struct {
	servertest.Suite
}

// blockingWriter blocks the first Write until release is closed
type blockingWriter struct {
	*httptest.ResponseRecorder

	once    sync.Once
	started chan struct{}
	release chan struct{}
}

func (w *blockingWriter) Write(b []byte) (int, error) {
	w.once.Do(func() { close(w.started) })
	<-w.release
	return w.ResponseRecorder.Write(b)
}

// serveBlocked serves an image through a blockingWriter and returns once the write has started.
// finish unblocks the writer and waits until serving has finished (idempotent).
func (s *HealthTestSuite) serveBlocked(router http.Handler) (rw *blockingWriter, finish func()) {
	rw = &blockingWriter{
		ResponseRecorder: httptest.NewRecorder(),
		started:          make(chan struct{}),
		release:          make(chan struct{}),
	}
	done := make(chan struct{})
	finish = sync.OnceFunc(func() {
		close(rw.release)
		<-done
	})

	s.T().Cleanup(finish)

	go func() {
		defer close(done)
		router.ServeHTTP(rw, httptest.NewRequest(
			http.MethodGet, "/unsafe/rs:fill:50:50/plain/local:///test1.png", nil,
		))
	}()

	select {
	case <-rw.started:
	case <-time.After(5 * time.Second):
		s.FailNow("response write has not started")
	}

	return rw, finish
}

func (s *HealthTestSuite) health(router http.Handler) int {
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/health", nil))
	return rr.Code
}

func (s *HealthTestSuite) TestStalledWorkersFailHealth() {
	s.Config().Workers.WorkersNumber = 1
	s.Config().Workers.StallTimeout = 100 * time.Millisecond

	router, err := s.Imgproxy().BuildRouter()
	s.Require().NoError(err)

	rw, finish := s.serveBlocked(router)
	defer finish()

	time.Sleep(300 * time.Millisecond)
	s.Equal(http.StatusInternalServerError, s.health(router))

	finish()
	s.Equal(http.StatusOK, rw.Code)
	s.Equal(http.StatusOK, s.health(router))
}

func (s *HealthTestSuite) TestStallCheckDisabled() {
	s.Config().Workers.WorkersNumber = 1
	s.Config().Workers.StallTimeout = 0

	router, err := s.Imgproxy().BuildRouter()
	s.Require().NoError(err)

	rw, finish := s.serveBlocked(router)
	defer finish()

	time.Sleep(200 * time.Millisecond)
	s.Equal(http.StatusOK, s.health(router))

	finish()
	s.Equal(http.StatusOK, rw.Code)
}

func TestHealth(t *testing.T) {
	suite.Run(t, new(HealthTestSuite))
}
