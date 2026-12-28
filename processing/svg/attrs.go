package svg

import (
	"strings"

	"github.com/imgproxy/imgproxy/v4/internal/collections"
)

// defaultAttrs lists unprefixed attributes allowed on SVG-namespace elements.
// Names are lowercase: matching is case-insensitive. The list is global,
// not per element, like in DOMPurify.
//
// The base is DOMPurify's `svg` list (src/attrs.ts). The tail adds attributes
// real-world files use and DOMPurify lacks (SMIL, lighting, SVG fonts, ...).
var defaultAttrs = []string{
	// DOMPurify svg
	"accent-height", "accumulate", "additive", "alignment-baseline",
	"amplitude", "ascent", "attributename", "attributetype", "azimuth",
	"basefrequency", "baseline-shift", "begin", "bias", "by", "class", "clip",
	"clippathunits", "clip-path", "clip-rule", "color", "color-interpolation",
	"color-interpolation-filters", "color-profile", "color-rendering", "cx",
	"cy", "d", "dx", "dy", "diffuseconstant", "direction", "display",
	"divisor", "dominant-baseline", "dur", "edgemode", "elevation", "end",
	"exponent", "fill", "fill-opacity", "fill-rule", "filter", "filterunits",
	"flood-color", "flood-opacity", "font-family", "font-size",
	"font-size-adjust", "font-stretch", "font-style", "font-variant",
	"font-weight", "fx", "fy", "g1", "g2", "glyph-name", "glyphref",
	"gradientunits", "gradienttransform", "height", "href", "id",
	"image-rendering", "in", "in2", "intercept", "k", "k1", "k2", "k3", "k4",
	"kerning", "keypoints", "keysplines", "keytimes", "lang", "lengthadjust",
	"letter-spacing", "kernelmatrix", "kernelunitlength", "lighting-color",
	"local", "marker-end", "marker-mid", "marker-start", "markerheight",
	"markerunits", "markerwidth", "maskcontentunits", "maskunits", "max",
	"mask", "mask-type", "media", "method", "mode", "min", "name",
	"numoctaves", "offset", "operator", "opacity", "order", "orient",
	"orientation", "origin", "overflow", "paint-order", "path", "pathlength",
	"patterncontentunits", "patterntransform", "patternunits",
	"pointer-events", "points", "preservealpha", "preserveaspectratio",
	"primitiveunits", "r", "rx", "ry", "radius", "refx", "refy", "repeatcount",
	"repeatdur", "restart", "result", "rotate", "scale", "seed",
	"shape-rendering", "slope", "specularconstant", "specularexponent",
	"spreadmethod", "startoffset", "stddeviation", "stitchtiles", "stop-color",
	"stop-opacity", "stroke-dasharray", "stroke-dashoffset", "stroke-linecap",
	"stroke-linejoin", "stroke-miterlimit", "stroke-opacity", "stroke",
	"stroke-width", "style", "surfacescale", "systemlanguage", "tabindex",
	"tablevalues", "targetx", "targety", "transform", "transform-origin",
	"text-anchor", "text-decoration", "text-orientation", "text-rendering",
	"textlength", "type", "u1", "u2", "unicode", "values", "vector-effect",
	"viewbox", "visibility", "version", "vert-adv-y", "vert-origin-x",
	"vert-origin-y", "width", "word-spacing", "wrap", "writing-mode",
	"xchannelselector", "ychannelselector", "x", "x1", "x2", "y", "y1", "y2",
	"z", "zoomandpan",

	// Not in DOMPurify
	"from", "to", "calcmode", "target", "rel", "role",
	"requiredfeatures", "requiredextensions", "baseprofile",
	"mix-blend-mode", "isolation", "enable-background", "white-space",
	"unicode-bidi", "fr", "contentstyletype", "transform-box",
	"pointsatx", "pointsaty", "pointsatz", "limitingconeangle",
	"glyph-orientation-horizontal", "glyph-orientation-vertical",
	"horiz-adv-x", "horiz-origin-x", "units-per-em", "unicode-range",
	"panose-1", "x-height", "cap-height", "bbox", "alphabetic", "hanging",
	"ideographic", "mathematical", "underline-position", "underline-thickness",
	"strikethrough-position", "strikethrough-thickness", "overline-position",
	"overline-thickness", "stemh", "stemv", "widths", "arabic-form",
	"rendering-intent", "viewtarget", "filterres", "cursor", "focusable",
	"font-variant-caps", "font-variant-east-asian", "font-variant-ligatures",
	"font-variant-numeric", "font-kerning", "text-overflow",
}

// defaultAttrSet is defaultAttrs as a set.
var defaultAttrSet = collections.NewFoldedStringSet(defaultAttrs...)

// xlinkAttrs and xmlAttrs list allowed attributes in the xlink and xml
// namespaces, whatever prefix they are bound to.
var (
	xlinkAttrs = collections.NewFoldedStringSet("href", "title")
	xmlAttrs   = collections.NewFoldedStringSet("space", "id", "lang")
)

// deniedAttrs are removed from all elements regardless of the allowlist:
// they run script or hijack forms of the page the SVG is inlined into.
var deniedAttrs = collections.NewFoldedStringSet("formaction", "srcdoc")

// rawTextTags are the elements whose contents HTML parsers treat as text up to
// the closing tag, wherever it is: even in an attribute value or a comment.
var rawTextTags = strings.Fields(
	"style script title xmp textarea noscript iframe noembed noframes",
)

// hasRawTextEndTag reports whether s contains a closing raw-text tag
// ("</script", "</style", ...). For example, `</style><script>...` in
// an attribute value inside an HTML <style> would start live markup.
func hasRawTextEndTag(s string) bool {
	for offset := 0; offset < len(s); {
		i := strings.Index(s[offset:], "</")
		if i < 0 {
			break
		}

		start := offset + i + 2

		for _, tag := range rawTextTags {
			if hasPrefixFold(s[start:], tag) {
				return true
			}
		}

		offset = start
	}

	return false
}

// isEventAttr reports whether the (local) attribute name is an event handler
// (onclick, onload, ...). Event handlers run script, so they are dropped
// regardless of the attribute allowlist; matching on the "on" prefix also
// covers handlers that SVG or browsers may add later.
func isEventAttr(name string) bool {
	return hasPrefixFold(name, "on")
}

// isDataOrAriaAttr reports whether the attribute is data-* or aria-*.
// These families are open-ended (names are chosen by the author) and can't be
// listed in the allowlist, but they are inert, so they are allowed by prefix.
func isDataOrAriaAttr(name string) bool {
	return hasPrefixFold(name, "data-") || hasPrefixFold(name, "aria-")
}

// isASCIILetter reports whether c is an ASCII letter (A-Z or a-z).
func isASCIILetter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// hasPrefixFold reports whether s starts with the ASCII prefix, ignoring case.
func hasPrefixFold(s, prefix string) bool {
	if len(s) < len(prefix) {
		return false
	}

	return strings.EqualFold(s[:len(prefix)], prefix)
}
