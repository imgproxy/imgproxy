package xmlparser

import (
	"bytes"
	"html"
	"regexp"
	"strings"
)

// maxEntityExpansionBytes bounds the total bytes a document's entity
// references may expand to, so a small SVG can't amplify into a huge
// allocation and OOM-kill the process.
const maxEntityExpansionBytes = 1 << 20 // 1 MiB

var entityDeclRe = regexp.MustCompile(`<!ENTITY\s+(\S+)\s+("[^"]+"|'[^']+')\s*>`)
var entityCommentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
var entityPIRe = regexp.MustCompile(`(?s)<\?.*?\?>`)

// ParseEntityMap searches for a DOCTYPE directive in the given nodes
// and extracts entity declarations into a map.
func ParseEntityMap(nodes []Token) map[string][]byte {
	// Find doctype
	var doctype *Directive
	for _, node := range nodes {
		if dir, ok := node.(*Directive); ok {
			doctype = dir
			break
		}
	}

	if doctype == nil {
		return nil
	}

	start := bytes.IndexByte(doctype.Data, '[')
	if start == -1 {
		return nil
	}

	data := doctype.Data[start:]

	// Remove comments and processing instructions to avoid false positives:
	// XML parsers don't read entity declarations from inside them.
	if bytes.Contains(data, commentStart) {
		data = entityCommentRe.ReplaceAll(data, []byte{})
	}

	if bytes.Contains(data, procInstStart) {
		data = entityPIRe.ReplaceAll(data, []byte{})
	}

	matches := entityDeclRe.FindAllSubmatch(data, -1)
	if matches == nil {
		return nil
	}

	em := make(map[string][]byte, len(matches))
	for _, match := range matches {
		name := match[1]
		value := bytes.Trim(match[2], `"'`)
		em[string(name)] = value
	}

	return em
}

// ReplaceEntitiesBytes replaces XML entities in the given byte slice
// according to the provided entity map. A non-nil budget caps total
// expansion; nil means no limit.
func ReplaceEntitiesBytes(data []byte, em map[string][]byte, budget *int) ([]byte, error) {
	return replaceEntities(data, em, bytes.IndexByte, budget)
}

// ReplaceEntitiesString replaces XML entities in the given string
// according to the provided entity map. A non-nil budget caps total
// expansion; nil means no limit.
func ReplaceEntitiesString(data string, em map[string][]byte, budget *int) (string, error) {
	return replaceEntities(data, em, strings.IndexByte, budget)
}

// replaceEntities substitutes &name; references from em. When budget is
// non-nil, each substituted value's length is charged against it and a
// SyntaxError is returned, before allocating, once it would go negative.
func replaceEntities[T string | []byte](
	data T,
	em map[string][]byte,
	indexFn func(T, byte) int,
	budget *int,
) (T, error) {
	var replaced []byte

	searchInd := 0

	for {
		// Find the entity start
		i := indexFn(data[searchInd:], '&')
		if i == -1 {
			break
		}
		i += searchInd

		// Find the entity end
		j := indexFn(data[i:], ';')
		if j == -1 {
			break
		}
		j += i

		// Get the entity name
		name := data[i+1 : j]

		// Find the replacement value
		if val, ok := em[string(name)]; ok {
			if budget != nil {
				if *budget -= len(val); *budget < 0 {
					return data, newSyntaxError(
						"entity expansion is too large (max %d bytes)", maxEntityExpansionBytes,
					)
				}
			}

			// If this is the first replacement, prealloc the replaced slice
			if len(replaced) == 0 {
				replaced = make([]byte, 0, len(data))
			}

			// Append the data before the entity and the replacement value
			replaced = append(replaced, data[:i]...)
			replaced = append(replaced, val...)

			// Move the data pointer forward and reset search index
			data = data[j+1:]
			searchInd = 0
		} else {
			// Didn't find replacement, just move the search index forward
			searchInd = j + 1
		}
	}

	// If no replacements were made, return the original data
	if len(replaced) == 0 {
		return data, nil
	}

	// Append any remaining data after the last entity
	replaced = append(replaced, data...)

	return T(replaced), nil
}

// UnescapeString decodes character references in an attribute value the way
// browsers do. Unlike [html.UnescapeString], it always decodes numeric references
// without the trailing semicolon: the former skips single-digit ones ("&#9").
func UnescapeString(s string) string {
	i := strings.IndexByte(s, '&')
	if i < 0 {
		return s
	}

	// Add missing semicolons to numeric character references.
	// The buffer is allocated only when a semicolon is actually missing.
	var (
		b    strings.Builder
		last int
	)

	for i >= 0 {
		j := i + 1

		if j < len(s) && s[j] == '#' {
			j++

			isDigitFn := isDigit
			if j < len(s) && (s[j] == 'x' || s[j] == 'X') {
				j++
				isDigitFn = isHexDigit
			}

			start := j
			for j < len(s) && isDigitFn(s[j]) {
				j++
			}

			// Digits found and no trailing semicolon: add one
			if j > start && (j == len(s) || s[j] != ';') {
				if last == 0 {
					b.Grow(len(s) + 4)
				}
				b.WriteString(s[last:j])
				b.WriteByte(';')
				last = j
			}
		}

		k := strings.IndexByte(s[j:], '&')
		if k < 0 {
			break
		}
		i = j + k
	}

	if last > 0 {
		b.WriteString(s[last:])
		s = b.String()
	}

	return html.UnescapeString(s)
}

func isDigit(c byte) bool {
	return '0' <= c && c <= '9'
}

func isHexDigit(c byte) bool {
	return isDigit(c) || ('a' <= c && c <= 'f') || ('A' <= c && c <= 'F')
}
