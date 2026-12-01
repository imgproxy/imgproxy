package asyncbuffer_test

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"runtime"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/imgproxy/imgproxy/v4/asyncbuffer"
	"github.com/imgproxy/imgproxy/v4/imagetype"
)

// closerReader wraps an io.Reader and implements io.ReadCloser.
type closerReader struct {
	r io.Reader
}

func (c *closerReader) Read(p []byte) (int, error) {
	return c.r.Read(p)
}

func (c *closerReader) Close() error {
	return nil
}

func TestAsyncBufferIssue1753(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 60, 1200))
	for y := 0; y < 1200; y++ {
		for x := 0; x < 60; x++ {
			img.Set(x, y, color.RGBA{
				R: uint8(x),
				G: uint8(y),
				B: 128,
				A: 255,
			})
		}
	}

	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, nil))
	jpegBytes := buf.Bytes()

	const goroutines = 32

	for i := 0; i < 50; i++ {
		src := &closerReader{r: bytes.NewReader(jpegBytes)}
		ab := asyncbuffer.New(src, len(jpegBytes))

		errs := make([]error, goroutines)
		types := make([]imagetype.Type, goroutines)

		var wg sync.WaitGroup
		for g := 0; g < goroutines; g++ {
			wg.Add(1)
			go func(g int) {
				defer wg.Done()
				got, err := imagetype.Detect(ab.Reader(), "", ".jpg")
				errs[g] = err
				types[g] = got
			}(g)
		}
		wg.Wait()

		for g := 0; g < goroutines; g++ {
			require.NoError(t, errs[g])
			require.Equal(t, imagetype.JPEG, types[g])
		}

		require.NoError(t, ab.Close())
		runtime.Gosched()
	}

	runtime.GC()
}
