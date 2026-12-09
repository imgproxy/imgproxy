package gcs_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/fsouza/fake-gcs-server/fakestorage"
	"github.com/imgproxy/imgproxy/v4/storage"
	"github.com/imgproxy/imgproxy/v4/storage/gcs"
	"github.com/imgproxy/imgproxy/v4/storage/testsuite"
	"github.com/imgproxy/imgproxy/v4/testutil"
	"github.com/stretchr/testify/suite"
)

type ReaderTestSuite struct {
	testsuite.ReaderSuite

	gcsStorage testutil.LazyObj[*gcsStorageWrapper]
}

func (s *ReaderTestSuite) SetupSuite() {
	s.ReaderSuite.SetupSuite()

	s.TestContainer = "test-container"
	s.TestObjectKey = "test-object.txt"

	// Prepare GCS storage with initial objects
	gcsInitialObjects := []fakestorage.Object{
		{
			BucketName: s.TestContainer,
			Name:       s.TestObjectKey,
			Updated:    time.Now(),
			Content:    s.TestData,
		},
		{
			BucketName: "denied",
			Name:       s.TestObjectKey,
			Updated:    time.Now(),
			Content:    s.TestData,
		},
	}

	// Initialize GCS storage
	s.gcsStorage, _ = NewLazySuiteStorage(s.Lazy(), gcsInitialObjects)

	s.Storage, _ = testutil.NewLazySuiteObj(s,
		func() (storage.Reader, error) {
			return s.gcsStorage().Storage, nil
		},
	)
}

// TestDeniedContainerBypass checks that special characters in the bucket name
// can't be used to bypass the denied buckets list.
func (s *ReaderTestSuite) TestDeniedContainerBypass() {
	config := gcs.NewDefaultConfig()
	config.Endpoint = s.gcsStorage().Server().PublicURL() + "/storage/v1/"
	config.TestNoAuth = true

	s.RequireDeniedContainerBypassBlocked(
		"denied",
		func(tr *http.Transport, denied []string) (storage.Reader, error) {
			config.DeniedBuckets = denied

			return gcs.New(&config, tr)
		},
	)
}

func TestReader(t *testing.T) {
	suite.Run(t, new(ReaderTestSuite))
}
