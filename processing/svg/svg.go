package svg

import (
	"bytes"
	"errors"
	"strings"
	"sync"

	"github.com/imgproxy/imgproxy/v4/imagedata"
	"github.com/imgproxy/imgproxy/v4/imagetype"
	"github.com/imgproxy/imgproxy/v4/internal/collections"
	"github.com/imgproxy/imgproxy/v4/options"
	"github.com/imgproxy/imgproxy/v4/xmlparser"
)

const (
	href = "href"

	svgNS   = "http://www.w3.org/2000/svg"
	xlinkNS = "http://www.w3.org/1999/xlink"
)

// rawTextTags are the elements whose contents HTML parsers treat as text up to
// the closing tag, wherever it is: even in an attribute value or a comment.
var rawTextTags = strings.Fields(
	"style script title xmp textarea noscript iframe noembed noframes",
)

// deniedAnimationTargets lists attributes that SMIL animations must not target,
// since animating them can turn a safe link into a javascript: one.
var deniedAnimationTargets = collections.NewFoldedStringSet(href, "src")

// pool represents temorary pool for svg sanitized data
var pool = sync.Pool{
	New: func() any {
		return bytes.NewBuffer(nil)
	},
}

// Processor provides SVG processing capabilities
type Processor struct {
	config *Config

	// tags and attrs are the effective allowlists (lowercase names)
	tags  collections.FoldedStringSet
	attrs collections.FoldedStringSet
}

// New creates a new SVG processor instance
func New(config *Config) *Processor {
	p := &Processor{
		config: config,
		tags:   defaultTagSet,
		attrs:  defaultAttrSet,
	}

	if len(config.AllowedTags) > 0 {
		p.tags = applyListOverrides(defaultTags, config.AllowedTags)
	}

	if len(config.AllowedAttrs) > 0 {
		p.attrs = applyListOverrides(defaultAttrs, config.AllowedAttrs)
	}

	return p
}

// Process processes the given image data.
// It always returns a value that the caller owns independently (either a new
// ImageData or a Ref() of the original), so the caller can Close() it without
// worrying about whether it is the same object as the input.
func (p *Processor) Process(o *options.Options, data imagedata.ImageData) (imagedata.ImageData, error) {
	if data.Format() != imagetype.SVG {
		return data.Ref(), nil
	}

	processed, err := p.sanitize(data)
	if err != nil {
		return nil, err
	}

	return processed, nil
}

// sanitize sanitizes the SVG data.
// It keeps only allowlisted elements and attributes and strips everything that
// can run script, including processing instructions and unsafe comments.
// When no transformation is needed, it returns a Ref() of the input so the
// caller always gets independent ownership.
func (p *Processor) sanitize(data imagedata.ImageData) (imagedata.ImageData, error) {
	if !p.config.Sanitize {
		return data.Ref(), nil
	}

	doc, err := xmlparser.NewDocument(data.Reader())
	if err != nil {
		return nil, newSanitizeError(err)
	}

	// Expand DOCTYPE-declared entities so that the checks below see the
	// same values a consumer expanding them would.
	if err := doc.ReplaceEntities(); err != nil {
		return nil, newSanitizeError(err)
	}

	// Sanitize the document's children
	doc.FilterChildren(func(child xmlparser.Token) bool {
		return isXMLDeclaration(child) || p.sanitizeToken(child)
	})

	buf, ok := pool.Get().(*bytes.Buffer)
	if !ok {
		return nil, newSanitizeError(errors.New("svg.Sanitize: failed to get buffer from pool"))
	}
	buf.Reset()

	cancel := func() {
		pool.Put(buf)
	}

	// Write the sanitized document to the buffer
	if err := doc.WriteTo(buf); err != nil {
		cancel()
		return nil, newSanitizeError(err)
	}

	// Create new ImageData from the sanitized buffer
	newData := imagedata.NewFromBytesWithFormat(
		imagetype.SVG,
		buf.Bytes(),
	)
	newData.AddCancel(cancel)

	return newData, nil
}

// isXMLDeclaration reports whether the token is a well-formed <?xml ...?>.
func isXMLDeclaration(token xmlparser.Token) bool {
	pi, ok := token.(*xmlparser.ProcInst)

	return ok && string(pi.Target) == "xml" && !bytes.ContainsAny(pi.Inst, "<>")
}

// cdataEscaper escapes the contents of a CDATA section to be used as plain text.
var cdataEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// sanitizeToken sanitizes a single token.
// It returns true if the token should be kept, false if it should be removed.
func (p *Processor) sanitizeToken(token xmlparser.Token) bool {
	switch t := token.(type) {
	case *xmlparser.Node:
		return p.sanitizeElement(t)

	case *xmlparser.Text:
		// HTML parsers don't support CDATA inside HTML elements and treat its
		// contents as markup, so convert it to plain text.
		if t.CData {
			t.Data = []byte(cdataEscaper.Replace(string(t.Data)))
			t.CData = false
		}

		return true

	case *xmlparser.Comment:
		return !isUnsafeComment(string(t.Data))

	default:
		// Processing instructions: HTML parsers end them earlier than XML ones,
		// so they can hide markup. <?xml-stylesheet?> can also run XSLT.
		//
		// DOCTYPE: entities are already expanded, so it is no longer needed.
		// Strip it to prevent various attacks like "Billion laughs".
		return false
	}
}

// isUnsafeComment reports whether HTML parsers end the comment earlier than XML
// ones, so it can hide markup: "<!-->", "<!--->", or "</style>" inside an HTML <style>.
// The parser already rejects comments with "--" inside.
func isUnsafeComment(data string) bool {
	return strings.HasPrefix(data, ">") ||
		strings.HasPrefix(data, "->") ||
		hasRawTextEndTag(data)
}

// isSafeStyleCData reports whether the token is a CDATA section without "<",
// so it can't contain HTML markup. "<" is rare in CSS, and escaping it is harmless.
func isSafeStyleCData(token xmlparser.Token) bool {
	t, ok := token.(*xmlparser.Text)

	return ok && t.CData && !bytes.ContainsRune(t.Data, '<')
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

// sanitizeElement sanitizes a single SVG element.
// It returns true if the element should be kept, false if it should be removed.
func (p *Processor) sanitizeElement(el *xmlparser.Node) bool {
	if el == nil {
		return false
	}

	// HTML reads a name not starting with an ASCII letter as text, turning its
	// attributes into live markup when inlined. Drop it and its subtree.
	if name := el.Name.String(); len(name) == 0 || !isASCIILetter(name[0]) {
		return false
	}

	tagName := el.Name.Local()

	// Strip <script>, <iframe>, <form>, <meta>, etc. in any namespace,
	// unless the user explicitly allowed them
	if deniedTags.Has(tagName) && !p.tags.Has(tagName) {
		return false
	}

	// Elements in the SVG namespace must be allowlisted.
	// Elements in other namespaces (editor data, XHTML inside <foreignObject>, ...)
	// are kept, only their attributes are filtered.
	isSVG := el.NSURI == "" || el.NSURI == svgNS
	if isSVG && !p.tags.Has(tagName) {
		return false
	}

	// Strip SMIL animations that mutate link attributes
	if isUnsafeAnimation(el) {
		return false
	}

	rule := hrefRuleFor(tagName)

	// Keep only allowlisted attributes with safe values
	el.Attrs.Filter(func(attr *xmlparser.Attribute) bool {
		return p.isAllowedAttr(attr, isSVG) && isAllowedHref(attr, rule)
	})

	isStyle := strings.EqualFold(tagName, "style")

	// Recurse into children
	el.FilterChildren(func(child xmlparser.Token) bool {
		return (isStyle && isSafeStyleCData(child)) || p.sanitizeToken(child)
	})

	// Keep this element
	return true
}

// isAllowedAttr reports whether the attribute can be kept.
// isSVG tells whether the element is in the SVG namespace.
func (p *Processor) isAllowedAttr(attr *xmlparser.Attribute, isSVG bool) bool {
	prefix, local := attr.Name.Split()

	var allowed bool

	switch {
	case prefix == "" && local == "xmlns", prefix == "xmlns":
		// Namespace declarations
		allowed = true
	case prefix == "":
		if isEventAttr(local) || deniedAttrs.Has(local) {
			break
		}

		if isSVG {
			allowed = p.attrs.Has(local) || isDataOrAriaAttr(local)
		} else {
			allowed = true
		}
	default:
		switch attr.NSURI {
		case xlinkNS:
			allowed = xlinkAttrs.Has(local)
		case xmlparser.NamespaceXML:
			allowed = xmlAttrs.Has(local)
		default:
			allowed = !isEventAttr(local)
		}
	}

	return allowed && !hasRawTextEndTag(attr.Value)
}

// isUnsafeAnimation reports whether el is a SMIL animation element that targets
// a link attribute (href, src) or an event handler attribute (on*).
// The animated value is not inspected.
func isUnsafeAnimation(el *xmlparser.Node) bool {
	tagName := el.Name.Local()
	if !strings.EqualFold(tagName, "animate") && !strings.EqualFold(tagName, "set") {
		return false
	}

	for attr := range el.Attrs.Iter() {
		// HTML parsers fix the case of both the element and the attribute names
		// when the SVG is inlined, so match them case-insensitively.
		if strings.EqualFold(attr.Name.String(), "attributeName") && isUnsafeAnimationTarget(attr.Value) {
			return true
		}
	}

	return false
}

// isUnsafeAnimationTarget reports whether the attributeName value refers to
// a link attribute or an event handler.
func isUnsafeAnimationTarget(target string) bool {
	// The parser keeps attribute values verbatim, but consumers decode
	// character references (e.g. "&#x68;ref" -> "href"), so decode before comparing.
	target = strings.TrimSpace(xmlparser.UnescapeString(target))
	local := xmlparser.Name(target).Local()

	return isEventAttr(local) || deniedAnimationTargets.Has(local)
}
