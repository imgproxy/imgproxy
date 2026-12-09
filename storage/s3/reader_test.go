package s3_test

import (
	"bytes"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/imgproxy/imgproxy/v4/storage"
	"github.com/imgproxy/imgproxy/v4/storage/s3"
	"github.com/imgproxy/imgproxy/v4/storage/testsuite"
	"github.com/imgproxy/imgproxy/v4/testutil"
	"github.com/stretchr/testify/suite"
)

type ReaderTestSuite struct {
	testsuite.ReaderSuite

	s3Storage testutil.LazyObj[*s3StorageWrapper]
}

func (s *ReaderTestSuite) SetupSuite() {
	s.ReaderSuite.SetupSuite()

	s.TestContainer = "test-container"
	s.TestObjectKey = "test-object.txt"

	// Initialize S3 storage
	s.s3Storage, _ = NewLazySuiteStorage(s.Lazy())

	s.Storage, _ = testutil.NewLazySuiteObj(s,
		func() (storage.Reader, error) {
			return s.s3Storage().Storage, nil
		},
	)
}

func (s *ReaderTestSuite) SetupTest() {
	// Recreate S3 blob for each test using backend directly
	backend := s.s3Storage().Server().Backend()
	metadata := map[string]string{
		"Content-Type":  "application/octet-stream",
		"Last-Modified": time.Now().Format(http.TimeFormat),
	}
	_, err := backend.PutObject(s.TestContainer, s.TestObjectKey, metadata,
		bytes.NewReader(s.TestData), int64(len(s.TestData)), nil)
	s.Require().NoError(err)
}

// TestDeniedContainerBypass checks that special characters in the bucket name
// can't be used to bypass the denied buckets list.
func (s *ReaderTestSuite) TestDeniedContainerBypass() {
	server := s.s3Storage().Server()

	s.Require().NoError(server.Backend().CreateBucket("denied"))

	_, err := server.Backend().PutObject("denied", s.TestObjectKey, nil,
		bytes.NewReader(s.TestData), int64(len(s.TestData)), nil)
	s.Require().NoError(err)

	os.Setenv("AWS_ACCESS_KEY_ID", "TEST")
	os.Setenv("AWS_SECRET_ACCESS_KEY", "TEST")
	os.Setenv("AWS_REGION", "us-east-1")

	config := s3.NewDefaultConfig()
	config.Endpoint = server.URL()
	config.Region = "us-east-1"
	config.EndpointUsePathStyle = true

	s.RequireDeniedContainerBypassBlocked(
		"denied",
		func(tr *http.Transport, denied []string) (storage.Reader, error) {
			config.DeniedBuckets = denied

			return s3.New(&config, tr)
		},
	)
}

func TestReader(t *testing.T) {
	suite.Run(t, new(ReaderTestSuite))
}
