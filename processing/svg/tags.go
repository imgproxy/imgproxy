package svg

import "github.com/imgproxy/imgproxy/v4/internal/collections"

// defaultTags lists SVG-namespace elements that survive sanitization.
// Names are lowercase: matching is case-insensitive.
//
// The base is DOMPurify's `svg` and `svgFilters` lists (src/tags.ts).
// On top of that we keep elements DOMPurify forbids but which are common
// in real-world files. They are made safe by the per-element checks in
// sanitizeElement (href rules, SMIL link targets, denied descendants):
// use, animate, set, foreignObject, SVG fonts and a few legacy elements.
var defaultTags = []string{
	// DOMPurify svg
	"svg", "a", "altglyph", "altglyphdef", "altglyphitem", "animatecolor",
	"animatemotion", "animatetransform", "circle", "clippath", "defs", "desc",
	"ellipse", "filter", "font", "g", "glyph", "glyphref", "hkern", "image",
	"line", "lineargradient", "marker", "mask", "metadata", "mpath", "path",
	"pattern", "polygon", "polyline", "radialgradient", "rect", "stop",
	"style", "switch", "symbol", "text", "textpath", "title", "tref", "tspan",
	"view", "vkern",

	// DOMPurify svgFilters
	"feblend", "fecolormatrix", "fecomponenttransfer", "fecomposite",
	"feconvolvematrix", "fediffuselighting", "fedisplacementmap",
	"fedistantlight", "fedropshadow", "feflood", "fefunca", "fefuncb",
	"fefuncg", "fefuncr", "fegaussianblur", "feimage", "femerge",
	"femergenode", "femorphology", "feoffset", "fepointlight",
	"fespecularlighting", "fespotlight", "fetile", "feturbulence",

	// Not in DOMPurify, kept for fidelity
	"animate", "set", "use", "foreignobject",
	"color-profile", "cursor", "discard",
	"font-face", "font-face-format", "font-face-name", "font-face-src",
	"font-face-uri", "missing-glyph",
	"hatch", "hatchpath", "solidcolor",
	"mesh", "meshgradient", "meshpatch", "meshrow",
}

// defaultTagSet is defaultTags as a set.
var defaultTagSet = collections.NewFoldedStringSet(defaultTags...)

// deniedTags are removed with their subtree whatever namespace they are in,
// unless the user explicitly allows them via IMGPROXY_SANITIZE_SVG_ALLOWED_TAGS.
var deniedTags = collections.NewFoldedStringSet(
	"script", "iframe", "frame", "frameset", "portal", "form",
	"object", "embed", "applet", "meta", "base", "link",
)
