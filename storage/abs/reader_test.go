package abs_test

import (
	"crypto/rand"
	"net/http"
	"net/url"
	"testing"

	"github.com/imgproxy/imgproxy/v4/fetcher/transport"
	"github.com/imgproxy/imgproxy/v4/fetcher/transport/generichttp"
	"github.com/imgproxy/imgproxy/v4/storage"
	"github.com/imgproxy/imgproxy/v4/storage/abs"
	"github.com/imgproxy/imgproxy/v4/storage/testsuite"
	"github.com/imgproxy/imgproxy/v4/testutil"
	"github.com/stretchr/testify/suite"
)

const (
	testDataSize = 128
)

type ReaderTestSuite struct {
	testsuite.ReaderSuite

	absStorage testutil.LazyObj[*absStorageWrapper]
}

func (s *ReaderTestSuite) SetupSuite() {
	s.ReaderSuite.SetupSuite()

	// Generate random test data for content verification
	s.TestData = make([]byte, testDataSize)
	rand.Read(s.TestData)

	s.TestContainer = "test-container"
	s.TestObjectKey = "test-object.txt"

	// Initialize ABS storage
	s.absStorage, _ = NewLazySuiteStorage(s.Lazy())

	s.Storage, _ = testutil.NewLazySuiteObj(s,
		func() (storage.Reader, error) {
			return s.absStorage().Storage, nil
		},
	)
}

func (s *ReaderTestSuite) SetupTest() {
	// Recreate ABS blob for each test
	absBlob := s.absStorage().
		Client().
		ServiceClient().
		NewContainerClient(s.TestContainer).
		NewBlockBlobClient(s.TestObjectKey)
	_, err := absBlob.UploadBuffer(s.T().Context(), s.TestData, nil)
	s.Require().NoError(err)
}

// TestDeniedContainerBypass checks that percent-encoded special characters in the container
// name can't be used to bypass the denied containers list.
func (s *ReaderTestSuite) TestDeniedContainerBypass() {
	ctx := s.T().Context()

	_, err := s.absStorage().Client().UploadBuffer(ctx, "denied", s.TestObjectKey, s.TestData, nil)
	s.Require().NoError(err)

	config := abs.NewDefaultConfig()
	config.Endpoint = s.absStorage().Server().URL()
	config.Name = "testaccount"
	config.Key = "dGVzdGtleQ=="
	config.DeniedBuckets = []string{"denied"}

	tc := generichttp.NewDefaultConfig()
	tc.IgnoreSslVerification = true

	trans, err := generichttp.New(false, &tc)
	s.Require().NoError(err)

	st, err := abs.New(&config, trans)
	s.Require().NoError(err)

	rt := transport.NewRoundTripper(st, "")

	for _, src := range []string{
		"abs://denied/" + s.TestObjectKey,
		"abs://denied%3F/" + s.TestObjectKey,
		"abs://denied%23/" + s.TestObjectKey,
	} {
		u, err := url.Parse(transport.EscapeURL(src))
		s.Require().NoError(err)

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		s.Require().NoError(err)

		resp, err := rt.RoundTrip(req)
		if err == nil {
			s.Require().NotEqual(http.StatusOK, resp.StatusCode, src)
			resp.Body.Close()
		}
	}
}

func TestReader(t *testing.T) {
	suite.Run(t, new(ReaderTestSuite))
}
