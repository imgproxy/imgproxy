package vips_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/imgproxy/imgproxy/v4/imagedata"
	"github.com/imgproxy/imgproxy/v4/imagetype"
	"github.com/imgproxy/imgproxy/v4/testutil"
	"github.com/imgproxy/imgproxy/v4/vips"
	"github.com/stretchr/testify/require"
)

func TestIcoLoadInvalid(t *testing.T) {
	testData := testutil.NewTestDataProvider(func() *testing.T { return t })

	testCases := []struct {
		filename string
		errStr   string
	}{
		{"ico-bad1.ico", "ICO image data is too large"},
		{"ico-bad2.ico", "ICO image data is too small"},
		{"ico-bad3.ico", "ICO image data is too large"},
		{"ico-bad4.ico", "ICO image data is too small"},
		{"ico-bmp-bad-header-len.ico", "unexpected BMP header length"},
		{"ico-bmp-width-overflow.ico", "unable to load ICO image as BMP"},
		{"ico-bmp-numcolors-overflow.ico", "invalid BMP palette size"},
	}

	for _, tc := range testCases {
		t.Run(tc.filename, func(t *testing.T) {
			data := testData.Read(tc.filename)
			id := imagedata.NewFromBytesWithFormat(imagetype.ICO, data)
			defer id.Close()

			img := new(vips.Image)
			defer img.Clear()

			err := img.Load(id, 1.0, 0, 1)
			require.ErrorContains(t, err, tc.errStr)
		})
	}
}

// icoImage describes a square image of an ICO file
type icoImage struct {
	size int
	bpp  int
}

// buildIco makes an ICO file of blank BMP images in the given order
func buildIco(t *testing.T, images []icoImage) []byte {
	t.Helper()

	var dir, data bytes.Buffer

	write := func(buf *bytes.Buffer, values ...any) {
		for _, v := range values {
			require.NoError(t, binary.Write(buf, binary.LittleEndian, v))
		}
	}

	// ICONDIR
	write(&dir, uint16(0), uint16(1), uint16(len(images)))
	dataOffset := 6 + 16*len(images)

	for _, img := range images {
		palette := 0
		if img.bpp <= 8 {
			palette = 4 << img.bpp
		}

		pixels := (img.size*img.bpp + 31) / 32 * 4 * img.size
		mask := (img.size + 31) / 32 * 4 * img.size

		// ICONDIRENTRY, 256 is stored as 0
		write(
			&dir,
			uint8(img.size%256), uint8(img.size%256), uint8(0), uint8(0),
			uint16(1), uint16(img.bpp),
			uint32(40+palette+pixels+mask), uint32(dataOffset+data.Len()),
		)

		// BITMAPINFOHEADER, the height includes the mask
		write(
			&data,
			uint32(40), int32(img.size), int32(img.size*2), uint16(1), uint16(img.bpp),
			[24]byte{},
		)
		data.Write(make([]byte, palette+pixels+mask))
	}

	return append(dir.Bytes(), data.Bytes()...)
}

func TestIcoLoadBestImage(t *testing.T) {
	testCases := []struct {
		name   string
		images []icoImage
		size   int
		bands  int
	}{
		{"256 first", []icoImage{{256, 32}, {128, 32}, {48, 32}}, 256, 4},
		{"256 in the middle", []icoImage{{16, 32}, {256, 32}, {32, 32}}, 256, 4},
		{"256 last", []icoImage{{16, 32}, {48, 32}, {256, 32}}, 256, 4},
		{"descending", []icoImage{{48, 32}, {32, 32}, {16, 32}}, 48, 4},
		{"ascending", []icoImage{{16, 32}, {32, 32}, {48, 32}}, 48, 4},
		{"deepest last", []icoImage{{32, 4}, {32, 8}, {32, 32}}, 32, 4},
		{"deepest first", []icoImage{{32, 32}, {32, 8}, {32, 4}}, 32, 4},
		{"largest is not the deepest", []icoImage{{32, 32}, {48, 8}, {16, 32}}, 48, 3},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			id := imagedata.NewFromBytesWithFormat(imagetype.ICO, buildIco(t, tc.images))
			defer id.Close()

			img := new(vips.Image)
			defer img.Clear()

			require.NoError(t, img.Load(id, 1.0, 0, 1))
			require.NoError(t, img.CopyMemory())

			require.Equal(t, tc.size, img.Width())
			require.Equal(t, tc.size, img.Height())
			require.Equal(t, tc.bands, img.Bands())
		})
	}
}
