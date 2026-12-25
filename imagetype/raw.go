package imagetype

import (
	"github.com/imgproxy/imgproxy/v4/internal/collections"
)

var (
	// .RAW file extension list, they may mimic to .TIFF
	rawExtensions = collections.NewFoldedStringSet(
		".3fr",
		".adng",
		".arw",
		".cap",
		".cr2",
		".cr3",
		".crw",
		".data",
		".dcr",
		".dng",
		".eip",
		".erf",
		".fff",
		".gpr",
		".iiq",
		".k25",
		".kdc",
		".mef",
		".moc",
		".mos",
		".mdc",
		".mrw",
		".nef",
		".nrw",
		".orf",
		".ori",
		".pef",
		".ppm",
		".proraw",
		".raf",
		".raw",
		".rw2",
		".rwl",
		".sr2",
		".srf",
		".srw",
		".x3f",
	)

	// RAW image MIME types (in case extension is missing)
	rawMimeTypes = collections.NewSet(
		"image/x-hasselblad-3fr",
		"image/x-adobe-dng",
		"image/x-sony-arw",
		"image/x-phaseone-cap",
		"image/x-canon-cr2",
		"image/x-canon-cr3",
		"image/x-canon-crw",
		"image/x-kodak-dcr",
		"image/x-epson-erf",
		"image/x-hasselblad-fff",
		"image/x-gopro-gpr",
		"image/x-phaseone-iiq",
		"image/x-kodak-k25",
		"image/x-kodak-kdc",
		"image/x-mamiya-mef",
		"image/x-leaf-mos",
		"image/x-minolta-mrw",
		"image/x-nikon-nef",
		"image/x-nikon-nrw",
		"image/x-olympus-orf",
		"image/x-sony-ori",
		"image/x-pentax-pef",
		"image/x-apple-proraw",
		"image/x-fuji-raf",
		"image/x-raw",
		"image/x-panasonic-rw2",
		"image/x-leica-rwl",
		"image/x-sony-sr2",
		"image/x-sony-srf",
		"image/x-samsung-srw",
		"image/x-sigma-x3f",
	)
)

// IsRawExtOrMime checks if the given content type or extension belongs to a RAW image format
func IsRawExtOrMime(ct, ext string) bool {
	return rawExtensions.Has(ext) || rawMimeTypes.Has(ct)
}
