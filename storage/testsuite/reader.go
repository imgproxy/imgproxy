package testsuite

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/imgproxy/imgproxy/v4/fetcher"
	"github.com/imgproxy/imgproxy/v4/fetcher/transport"
	"github.com/imgproxy/imgproxy/v4/httpheaders"
	"github.com/imgproxy/imgproxy/v4/storage"
	"github.com/imgproxy/imgproxy/v4/testutil"
)

const (
	testDataSize = 128
)

type ReaderSuite struct {
	testutil.LazySuite

	Storage       testutil.LazyObj[storage.Reader]
	TestContainer string
	TestObjectKey string
	TestData      []byte

	SkipPartialContentChecks bool
}

func (s *ReaderSuite) SetupSuite() {
	// Generate random test data for content verification
	s.TestData = make([]byte, testDataSize)
	rand.Read(s.TestData)
}

// TestETagEnabled verifies that ETag header is returned in responses
func (s *ReaderSuite) TestETagEnabled() {
	ctx := s.T().Context()
	reqHeader := make(http.Header)

	response, err := s.Storage().GetObject(ctx, reqHeader, s.TestContainer, s.TestObjectKey, "")
	s.Require().NoError(err)
	s.Require().Equal(200, response.Status)
	s.Require().NotEmpty(response.Headers.Get(httpheaders.Etag))
	s.Require().NotNil(response.Body)

	response.Body.Close()
}

// TestIfNoneMatchReturns304 verifies that If-None-Match header causes 304 response when ETag matches
func (s *ReaderSuite) TestIfNoneMatchReturns304() {
	s.testConditionalHeaders(httpheaders.IfNoneMatch, httpheaders.Etag, http.StatusNotModified)
}

// TestUpdatedETagReturns200 verifies that a wrong If-None-Match header returns 200
func (s *ReaderSuite) TestUpdatedETagReturns200() {
	ctx := s.T().Context()

	// First, get the ETag
	reqHeader := make(http.Header)
	response, err := s.Storage().GetObject(ctx, reqHeader, s.TestContainer, s.TestObjectKey, "")
	s.Require().NoError(err)
	s.Require().Equal(200, response.Status)
	etag := response.Headers.Get(httpheaders.Etag)
	s.Require().NotEmpty(etag)
	response.Body.Close()

	// Now request with wrong ETag
	reqHeader = make(http.Header)
	reqHeader.Set(httpheaders.IfNoneMatch, etag+"_wrong")

	response, err = s.Storage().GetObject(ctx, reqHeader, s.TestContainer, s.TestObjectKey, "")
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, response.Status)
	s.Require().NotNil(response.Body)

	response.Body.Close()
}

// TestLastModifiedEnabled verifies that Last-Modified header is returned in responses
func (s *ReaderSuite) TestLastModifiedEnabled() {
	ctx := s.T().Context()
	reqHeader := make(http.Header)

	response, err := s.Storage().GetObject(ctx, reqHeader, s.TestContainer, s.TestObjectKey, "")
	s.Require().NoError(err)
	s.Require().Equal(200, response.Status)
	s.Require().NotEmpty(response.Headers.Get(httpheaders.LastModified))
	s.Require().NotNil(response.Body)

	response.Body.Close()
}

// TestIfModifiedSinceReturns304 verifies that If-Modified-Since header causes 304 response when date matches
func (s *ReaderSuite) TestIfModifiedSinceReturns304() {
	s.testConditionalHeaders(httpheaders.IfModifiedSince, httpheaders.LastModified, http.StatusNotModified)
}

// TestUpdatedLastModifiedReturns200 verifies that an older If-Modified-Since header returns 200
func (s *ReaderSuite) TestUpdatedLastModifiedReturns200() {
	ctx := s.T().Context()

	// First, get the Last-Modified time
	reqHeader := make(http.Header)
	response, err := s.Storage().GetObject(ctx, reqHeader, s.TestContainer, s.TestObjectKey, "")
	s.Require().NoError(err)
	s.Require().Equal(200, response.Status)
	lastModifiedStr := response.Headers.Get(httpheaders.LastModified)
	s.Require().NotEmpty(lastModifiedStr)
	response.Body.Close()

	lastModified, err := time.Parse(http.TimeFormat, lastModifiedStr)
	s.Require().NoError(err)

	// Now request with older If-Modified-Since
	reqHeader = make(http.Header)
	reqHeader.Set(httpheaders.IfModifiedSince, lastModified.Add(-time.Minute).Format(http.TimeFormat))

	response, err = s.Storage().GetObject(ctx, reqHeader, s.TestContainer, s.TestObjectKey, "")
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, response.Status)
	s.Require().NotNil(response.Body)

	response.Body.Close()
}

// TestRangeRequest verifies that Range header returns partial content
func (s *ReaderSuite) TestRangeRequest() {
	ctx := s.T().Context()
	reqHeader := make(http.Header)
	reqHeader.Set(httpheaders.Range, "bytes=10-19")

	response, err := s.Storage().GetObject(ctx, reqHeader, s.TestContainer, s.TestObjectKey, "")
	s.Require().NoError(err)

	if !s.SkipPartialContentChecks {
		s.Require().Equal(http.StatusPartialContent, response.Status)

		expectedRange := fmt.Sprintf("bytes 10-19/%d", len(s.TestData))
		s.Require().Equal(expectedRange, response.Headers.Get(httpheaders.ContentRange))
	}

	s.Require().Equal("10", response.Headers.Get(httpheaders.ContentLength))
	s.Require().NotNil(response.Body)

	// Read and verify the actual content (bytes 10-19 from testData)
	buf := make([]byte, 10)
	n, _ := response.Body.Read(buf)
	s.Require().Equal(10, n)
	s.Require().Equal(s.TestData[10:20], buf)

	response.Body.Close()
}

// TestObjectNotFound verifies that requesting a non-existent object returns 404
func (s *ReaderSuite) TestObjectNotFound() {
	ctx := s.T().Context()
	reqHeader := make(http.Header)

	response, err := s.Storage().GetObject(ctx, reqHeader, s.TestContainer, "nonexistent/object.png", "")
	s.Require().NoError(err)
	s.Require().Equal(http.StatusNotFound, response.Status)
}

// TestContainerNotFound verifies that requesting from a non-existent container returns 404
func (s *ReaderSuite) TestContainerNotFound() {
	if s.TestContainer == "" {
		s.T().Skip("Test container is blank: skipping test")
	}

	ctx := s.T().Context()
	reqHeader := make(http.Header)

	response, err := s.Storage().GetObject(ctx, reqHeader, "nonexistent-container", s.TestObjectKey, "")
	s.Require().NoError(err)
	s.Require().Equal(http.StatusNotFound, response.Status)
}

// pathRecorder records escaped paths of the requests sent through its transport.
type pathRecorder struct {
	mu    sync.Mutex
	paths []string
}

// newTransport returns an http.Transport that records the path of every request it sends.
func (r *pathRecorder) newTransport() *http.Transport {
	tr, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		tr = &http.Transport{}
	}

	tr = tr.Clone()
	tr.Proxy = func(req *http.Request) (*url.URL, error) {
		r.mu.Lock()
		defer r.mu.Unlock()

		r.paths = append(r.paths, req.URL.EscapedPath())

		return nil, nil
	}

	return tr
}

// reset forgets all recorded paths.
func (r *pathRecorder) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.paths = nil
}

// snapshot returns a copy of the recorded paths.
func (r *pathRecorder) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.paths)
}

// RequireDeniedContainerBypassBlocked checks that a storage created by newStorage with `container`
// in its denied list can't be tricked into reading from that container by special characters
// in the container name.
//
// The check is made on the requests the storage actually sends (recorded via the transport),
// so it doesn't depend on how the test server responds to them. To make sure the recorder
// actually sees requests, the same probe is first run against a storage with an empty denied
// list: it must reach the container.
func (s *ReaderSuite) RequireDeniedContainerBypassBlocked(
	container string,
	newStorage func(tr *http.Transport, denied []string) (storage.Reader, error),
) {
	hasContainer := func(p string) bool {
		return slices.Contains(strings.Split(p, "/"), container)
	}

	rec := &pathRecorder{}
	tr := rec.newTransport()

	// Control: without the denied list, the request must reach the container.
	open, err := newStorage(tr, nil)
	s.Require().NoError(err)

	controlPaths := s.probe(rec, s.newFetcher(open), "test://"+container+"/"+s.TestObjectKey)
	s.Require().True(
		slices.ContainsFunc(controlPaths, hasContainer),
		"control: no request reached %s, the recorder can't see requests", container,
	)

	st, err := newStorage(tr, []string{container})
	s.Require().NoError(err)

	f := s.newFetcher(st)

	for _, suffix := range []string{"", "%3F", "%23", "%2F", "%2F..", "/"} {
		src := "test://" + container + suffix + "/" + s.TestObjectKey

		for _, p := range s.probe(rec, f, src) {
			s.Require().False(hasContainer(p), "%s: request reached the denied container: %s", src, p)
		}
	}
}

func (s *ReaderSuite) testConditionalHeaders(reqValue, resValue string, status int) {
	ctx := s.T().Context()

	// First, get the initial header value
	reqHeader := make(http.Header)
	response, err := s.Storage().GetObject(ctx, reqHeader, s.TestContainer, s.TestObjectKey, "")
	s.Require().NoError(err)
	s.Require().Equal(200, response.Status)
	headerValue := response.Headers.Get(resValue)
	s.Require().NotEmpty(headerValue)
	response.Body.Close()

	// Now request with conditional header
	reqHeader = make(http.Header)
	reqHeader.Set(reqValue, headerValue)

	response, err = s.Storage().GetObject(ctx, reqHeader, s.TestContainer, s.TestObjectKey, "")
	s.Require().NoError(err)
	s.Require().Equal(status, response.Status)

	if response.Body != nil {
		response.Body.Close()
	}
}

// newFetcher returns a fetcher with st registered under the "test" scheme,
// the same way imgproxy registers its storages.
func (s *ReaderSuite) newFetcher(st storage.Reader) *fetcher.Fetcher {
	config := fetcher.NewDefaultConfig()

	f, err := fetcher.New(&config)
	s.Require().NoError(err)

	f.RegisterProtocol("test", transport.NewRoundTripper(st, ""))

	return f
}

// probe requests src through f exactly as imgproxy does (URL escaping, request building,
// protocol dispatch) and returns the paths of the requests the storage actually sent
// (as seen by rec).
func (s *ReaderSuite) probe(rec *pathRecorder, f *fetcher.Fetcher, src string) []string {
	req, err := f.BuildRequest(s.T().Context(), src, nil, nil)
	s.Require().NoError(err, src)

	defer req.Cancel()

	rec.reset()

	//nolint:errcheck // only the requests seen by the recorder matter, not the response
	resp, _ := req.Send()
	if resp != nil {
		defer resp.Body.Close()
	}

	return rec.snapshot()
}
