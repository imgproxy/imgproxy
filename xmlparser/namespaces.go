package xmlparser

import "strings"

const (
	// NamespaceXML is the namespace bound to the predefined `xml` prefix.
	NamespaceXML = "http://www.w3.org/XML/1998/namespace"

	// namespaceXMLNS is the namespace of xmlns declarations.
	namespaceXMLNS = "http://www.w3.org/2000/xmlns/"
)

// nsBindings holds the xmlns declarations of a single element and links to
// the enclosing ones. Inherited prefixes are not copied: that would take
// quadratic memory. It is immutable; nil means nothing is declared.
type nsBindings struct {
	parent    *nsBindings
	depth     int               // always greater than the parent's one
	defaultNS string            // effective default namespace, own or inherited
	prefixes  map[string]string // prefixes declared on this element only
}

// with returns the receiver extended with the xmlns declarations from attrs,
// or the receiver itself if there is nothing new.
func (s *nsBindings) with(attrs *Attributes) *nsBindings {
	var (
		inheritedNS string
		depth       int
		prefixes    map[string]string
	)

	if s != nil {
		inheritedNS = s.defaultNS
		depth = s.depth + 1
	}

	defaultNS := inheritedNS

	for attr := range attrs.Iter() {
		prefix, local := attr.Name.Split()

		switch {
		case prefix == "" && local == "xmlns":
			defaultNS = strings.TrimSpace(UnescapeString(attr.Value))
		case prefix == "xmlns":
			uri := strings.TrimSpace(UnescapeString(attr.Value))

			// Skip redundant redeclarations
			if s.lookup(local) == uri {
				continue
			}

			if prefixes == nil {
				prefixes = make(map[string]string)
			}

			prefixes[local] = uri
		}
	}

	if prefixes == nil && defaultNS == inheritedNS {
		return s
	}

	return &nsBindings{parent: s, depth: depth, defaultNS: defaultNS, prefixes: prefixes}
}

// elementNS returns the namespace of an element ("" if none or unresolved).
func (s *nsBindings) elementNS(name Name) string {
	prefix := name.Space()

	if prefix != "" {
		return s.lookup(prefix)
	}

	if s == nil {
		return ""
	}

	return s.defaultNS
}

// attrNS returns the namespace of an attribute.
// Unprefixed attributes have no namespace.
func (s *nsBindings) attrNS(name Name) string {
	prefix := name.Space()

	if name == "xmlns" || prefix == "xmlns" {
		return namespaceXMLNS
	}

	if prefix == "" {
		return ""
	}

	return s.lookup(prefix)
}

// lookup returns the namespace bound to the prefix ("" if unresolved).
func (s *nsBindings) lookup(prefix string) string {
	if prefix == "xml" {
		return NamespaceXML
	}

	for b := s; b != nil; b = b.parent {
		// An empty URI hides the inherited one
		if uri, ok := b.prefixes[prefix]; ok {
			return uri
		}

		// Should never happen: protects from an infinite loop if the chain is cyclic
		if b.parent != nil && b.parent.depth >= b.depth {
			return ""
		}
	}

	return ""
}
