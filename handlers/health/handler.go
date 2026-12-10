package health

import (
	"errors"
	"net/http"
	"time"

	"github.com/imgproxy/imgproxy/v4/errctx"
	"github.com/imgproxy/imgproxy/v4/httpheaders"
	"github.com/imgproxy/imgproxy/v4/server"
	"github.com/imgproxy/imgproxy/v4/vips"
	"github.com/imgproxy/imgproxy/v4/workers"
)

var (
	imgproxyIsRunningMsg = []byte("imgproxy is running")
	errWorkersStalled    = errors.New("all workers are busy and none of them has finished in time")
)

// Handler handles health requests
type Handler struct {
	workers      *workers.Workers
	stallTimeout time.Duration
}

// New creates new handler object
func New(workers *workers.Workers, stallTimeout time.Duration) *Handler {
	return &Handler{workers: workers, stallTimeout: stallTimeout}
}

// Execute handles the health request
func (h *Handler) Execute(
	reqID string,
	rw server.ResponseWriter,
	req *http.Request,
) *server.Error {
	var (
		status int
		msg    []byte
		ierr   errctx.Error
	)

	err := vips.Health()
	if err == nil && h.stallTimeout > 0 && h.workers.Stalled(h.stallTimeout) {
		err = errWorkersStalled
	}

	if err == nil {
		status = http.StatusOK
		msg = imgproxyIsRunningMsg
	} else {
		status = http.StatusInternalServerError
		msg = []byte("Error")
		ierr = errctx.Wrap(err)
	}

	if len(msg) == 0 {
		msg = []byte{' '}
	}

	// Log response only if something went wrong
	if ierr != nil {
		server.LogResponse(reqID, req, status, ierr)
	}

	rw.Header().Set(httpheaders.ContentType, "text/plain")
	rw.Header().Set(httpheaders.CacheControl, "no-cache")
	rw.WriteHeader(status)
	rw.Write(msg)

	return nil
}
