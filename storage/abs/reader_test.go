package abs_test

import (
	"crypto/rand"
	"crypto/tls"
	"net/http"
	"testing"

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

	s.RequireDeniedContainerBypassBlocked(
		"denied",
		func(tr *http.Transport, denied []string) (storage.Reader, error) {
			config.DeniedBuckets = denied

			tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}

			return abs.New(&config, tr)
		},
	)
}

func TestReader(t *testing.T) {
	suite.Run(t, new(ReaderTestSuite))
}
