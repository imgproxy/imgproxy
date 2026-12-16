package health

import (
	"net/http"

	"github.com/imgproxy/imgproxy/v4/errctx"
	"github.com/imgproxy/imgproxy/v4/httpheaders"
	"github.com/imgproxy/imgproxy/v4/server"
	"github.com/imgproxy/imgproxy/v4/vips"
	"github.com/imgproxy/imgproxy/v4/workers"
)

var imgproxyIsRunningMsg = []byte("imgproxy is running")

// Handler handles health requests
type Handler struct {
	workers *workers.Workers
}

// New creates new handler object
func New(workers *workers.Workers) *Handler {
	return &Handler{workers: workers}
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
	if err == nil && h.workers != nil {
		err = h.workers.CheckStalled()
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
