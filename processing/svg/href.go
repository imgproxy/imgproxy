package svg

import (
	"regexp"
	"strings"

	"github.com/imgproxy/imgproxy/v4/internal/collections"
	"github.com/imgproxy/imgproxy/v4/xmlparser"
)

// hrefSchemes lists schemes allowed in href/xlink:href on generic elements.
var hrefSchemes = collections.NewFoldedStringSet("http", "https")

// imageHrefSchemes is hrefSchemes plus "data", since <image> data: URIs are
// allowed.
var imageHrefSchemes = collections.NewFoldedStringSet("http", "https", "data")

// schemeRe matches a leading URI scheme, e.g. "https:" in "https://example.com".
var schemeRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// normalizeHref decodes entities and then strips what browsers strip before
// parsing a URL: tab, LF and CR anywhere, and leading/trailing C0 controls
// and spaces. Without this, "java&#9;script:" would look like a relative
// reference while browsers treat it as "javascript:".
func normalizeHref(value string) string {
	decoded := xmlparser.UnescapeString(value)

	// Remove control characters from the contents string.
	// By WHATWG URL spec, only tab, and cr/lf are removed.
	decoded = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, decoded)

	// Remove any remaining control characters / spaces from the beginning/end of the string.
	return strings.TrimFunc(decoded, func(r rune) bool {
		return r <= 0x20
	})
}

// isSafeHref reports whether value is safe to keep as href/xlink:href: empty,
// a fragment/relative reference, or using one of allowedSchemes after normalization.
func isSafeHref(value string, allowedSchemes collections.FoldedStringSet) bool {
	normalized := normalizeHref(value)

	if len(normalized) == 0 || normalized[0] == '#' {
		return true
	}

	scheme := schemeRe.FindString(normalized)
	if len(scheme) == 0 {
		// No scheme found: relative or protocol-relative reference.
		return true
	}

	return allowedSchemes.Has(strings.TrimSuffix(scheme, ":"))
}

// hrefRule is the href policy of an element.
type hrefRule int

const (
	// hrefRuleDefault allows http(s) and relative references (e.g. <a>).
	hrefRuleDefault hrefRule = iota
	// hrefRuleFragment allows only same-document references (<use>), since it
	// can import external/data content by reference.
	hrefRuleFragment
	// hrefRuleImage allows data: URIs in addition to the default (<image>, <img>,
	// ...), since they commonly embed raster/vector data that way.
	hrefRuleImage
)

// mediaTags lists elements that only display their URL as an image or media.
var mediaTags = collections.NewFoldedStringSet("image", "img", "picture", "source", "video", "audio")

// urlAttrs lists unprefixed attributes, other than href, that hold a URL.
var urlAttrs = collections.NewFoldedStringSet("src", "data", "poster", "background", "action")

// hrefRuleFor returns the href policy for the element name.
func hrefRuleFor(tagName string) hrefRule {
	switch {
	case strings.EqualFold(tagName, "use"):
		return hrefRuleFragment
	case mediaTags.Has(tagName):
		return hrefRuleImage
	default:
		return hrefRuleDefault
	}
}

// isURLAttr reports whether the attribute is href (with any prefix) or another
// attribute that holds a URL. Matching is case-insensitive: XML names are
// case-sensitive, but HTML parsers lowercase them when the SVG is inlined.
func isURLAttr(name xmlparser.Name) bool {
	prefix, local := name.Split()

	return strings.EqualFold(local, href) || (prefix == "" && urlAttrs.Has(local))
}

// isAllowedHref reports whether the attribute doesn't hold a URL, or holds one
// permitted by the rule.
func isAllowedHref(attr *xmlparser.Attribute, rule hrefRule) bool {
	if !isURLAttr(attr.Name) {
		return true
	}

	switch rule {
	case hrefRuleFragment:
		return len(attr.Value) == 0 || attr.Value[0] == '#'
	case hrefRuleImage:
		return isSafeHref(attr.Value, imageHrefSchemes)
	default:
		return isSafeHref(attr.Value, hrefSchemes)
	}
}
