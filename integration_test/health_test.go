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
// release unblocks the writer (idempotent), done is closed when serving has finished.
func (s *HealthTestSuite) serveBlocked(router http.Handler) (rw *blockingWriter, release func(), done chan struct{}) {
	rw = &blockingWriter{
		ResponseRecorder: httptest.NewRecorder(),
		started:          make(chan struct{}),
		release:          make(chan struct{}),
	}
	release = sync.OnceFunc(func() { close(rw.release) })
	done = make(chan struct{})

	s.T().Cleanup(release)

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

	return rw, release, done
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

	rw, release, done := s.serveBlocked(router)

	time.Sleep(300 * time.Millisecond)
	s.Equal(http.StatusInternalServerError, s.health(router))

	release()
	<-done
	s.Equal(http.StatusOK, rw.Code)
	s.Equal(http.StatusOK, s.health(router))
}

func (s *HealthTestSuite) TestStallCheckDisabledByDefault() {
	s.Config().Workers.WorkersNumber = 1

	router, err := s.Imgproxy().BuildRouter()
	s.Require().NoError(err)

	rw, release, done := s.serveBlocked(router)

	time.Sleep(200 * time.Millisecond)
	s.Equal(http.StatusOK, s.health(router))

	release()
	<-done
	s.Equal(http.StatusOK, rw.Code)
}

func TestHealth(t *testing.T) {
	suite.Run(t, new(HealthTestSuite))
}
