package swift_test

import (
	"net/http"
	"testing"

	"github.com/imgproxy/imgproxy/v4/storage"
	"github.com/imgproxy/imgproxy/v4/storage/swift"
	"github.com/imgproxy/imgproxy/v4/storage/testsuite"
	"github.com/imgproxy/imgproxy/v4/testutil"
	"github.com/ncw/swift/v2/swifttest"
	"github.com/stretchr/testify/suite"
)

type ReaderTestSuite struct {
	testsuite.ReaderSuite

	swiftStorage testutil.LazyObj[*swiftStorageWrapper]
}

func (s *ReaderTestSuite) SetupSuite() {
	s.ReaderSuite.SetupSuite()

	s.TestContainer = "test-container"
	s.TestObjectKey = "test-object.txt"

	// Initialize Swift storage
	s.swiftStorage, _ = NewLazySuiteStorage(s.Lazy())

	// Swift test storage returns 200 for range requests
	// We have to skip partial content checks
	s.SkipPartialContentChecks = true

	s.Storage, _ = testutil.NewLazySuiteObj(s,
		func() (storage.Reader, error) {
			return s.swiftStorage().Storage, nil
		},
	)
}

func (s *ReaderTestSuite) SetupTest() {
	// Recreate Swift blob for each test
	conn := s.swiftStorage().Connection()
	f, err := conn.ObjectCreate(
		s.T().Context(), s.TestContainer, s.TestObjectKey, true, "", "application/octet-stream", nil,
	)
	s.Require().NoError(err)
	n, err := f.Write(s.TestData)
	s.Require().Len(s.TestData, n)
	s.Require().NoError(err)
	f.Close()
}

// TestDeniedContainerBypass checks that special characters in the container name
// can't be used to bypass the denied containers list.
func (s *ReaderTestSuite) TestDeniedContainerBypass() {
	ctx := s.T().Context()
	conn := s.swiftStorage().Connection()

	s.Require().NoError(conn.ContainerCreate(ctx, "denied", nil))

	f, err := conn.ObjectCreate(ctx, "denied", s.TestObjectKey, true, "", "application/octet-stream", nil)
	s.Require().NoError(err)
	_, err = f.Write(s.TestData)
	s.Require().NoError(err)
	s.Require().NoError(f.Close())

	config := swift.NewDefaultConfig()
	config.AuthURL = s.swiftStorage().Server().URL()
	config.Username = swifttest.TEST_ACCOUNT
	config.APIKey = swifttest.TEST_ACCOUNT
	config.AuthVersion = 1

	s.RequireDeniedContainerBypassBlocked(
		"denied",
		func(tr *http.Transport, denied []string) (storage.Reader, error) {
			config.DeniedBuckets = denied

			return swift.New(ctx, &config, tr)
		},
	)
}

func TestReader(t *testing.T) {
	suite.Run(t, new(ReaderTestSuite))
}
