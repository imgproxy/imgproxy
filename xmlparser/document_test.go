package xmlparser_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/imgproxy/imgproxy/v4/xmlparser"
)

func TestDocumentParsing(t *testing.T) {
	testImagesPath, err := filepath.Abs("../testdata/test-images/svg-test-suite")
	require.NoError(t, err)

	err = filepath.Walk(testImagesPath, func(path string, info os.FileInfo, err error) error {
		require.NoError(t, err)

		// Skip directories
		if info.IsDir() {
			return nil
		}

		// Skip non-SVG files
		if filepath.Ext(path) != ".svg" {
			return nil
		}

		// Open the SVG file
		file, err := os.Open(path)
		require.NoError(t, err)
		defer file.Close()

		// Parse the document
		doc1, err := xmlparser.NewDocument(file)
		require.NoError(t, err, "Failed to parse SVG: %s", path)

		// Write the document back to a buffer
		buf := new(bytes.Buffer)
		err = doc1.WriteTo(buf)
		require.NoError(t, err, "Failed to write SVG: %s", path)

		// Parse the document again from the written buffer
		doc2, err := xmlparser.NewDocument(buf)
		require.NoError(t, err, "Failed to re-parse SVG: %s", path)

		// Ensure that the two documents are equivalent
		require.Equal(t, doc1, doc2, "Documents do not match after re-parsing: %s", path)

		return nil
	})

	require.NoError(t, err)
}

func TestEntityReplacement(t *testing.T) {
	svgData := []byte(`<?xml version="1.0"?>
<!DOCTYPE svg [
	<!ENTITY myEntity1 "EntityValue1">
	<!ENTITY myEntity2 'EntityValue2'>
	<!ENTITY myEntity3 '<g>EntityValue3</g>'>
]>
<svg width="100" height="100" xmlns="http://www.w3.org/2000/svg">
	<text x="10" y="20" arg1="Value with &myEntity1;" arg2='&myEntity2;'>
		&myEntity1; and &myEntity2;
	</text>
	&myEntity3;
	<style>
		<![CDATA[
			.textClass { content: "&myEntity1;"; }
		]]>
	</style>
</svg>`)

	expectedData := []byte(`<?xml version="1.0"?>
<!DOCTYPE svg [
	<!ENTITY myEntity1 "EntityValue1">
	<!ENTITY myEntity2 'EntityValue2'>
	<!ENTITY myEntity3 '<g>EntityValue3</g>'>
]>
<svg width="100" height="100" xmlns="http://www.w3.org/2000/svg">
	<text x="10" y="20" arg1="Value with EntityValue1" arg2="EntityValue2">
		EntityValue1 and EntityValue2
	</text>
	<g>EntityValue3</g>
	<style>
		<![CDATA[
			.textClass { content: "&myEntity1;"; }
		]]>
	</style>
</svg>`)

	doc, err := xmlparser.NewDocument(bytes.NewReader(svgData))
	require.NoError(t, err)

	doc.ReplaceEntities()

	var buf bytes.Buffer
	err = doc.WriteTo(&buf)
	require.NoError(t, err)

	require.Equal(t, string(expectedData), buf.String())

	// Check that the <g> element from the entity replacement is re-parsed as a proper node
	var svgNode, gNode *xmlparser.Node

	for n := range doc.ChildNodes() {
		if n.Name == "svg" {
			svgNode = n
			break
		}
	}
	require.NotNil(t, svgNode, "SVG node not found")

	for n := range svgNode.ChildNodes() {
		if n.Name == "g" {
			gNode = n
			break
		}
	}
	require.NotNil(t, gNode, "G node not found after entity replacement")

	textNode, ok := gNode.Children[0].(*xmlparser.Text)
	require.True(t, ok, "First child of <g> node is not a text node")
	require.Equal(t, "EntityValue3", string(textNode.Data),
		"Text node inside <g> does not have the expected content")
}

func BenchmarkDocumentParsing(b *testing.B) {
	testImagesPath, err := filepath.Abs("../testdata/test-images/svg-test-suite")
	if err != nil {
		b.Fatal(err)
	}

	samples := [][]byte{}

	err = filepath.Walk(testImagesPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			b.Fatal(err)
		}

		// Skip directories
		if info.IsDir() {
			return nil
		}

		// Skip non-SVG files
		if filepath.Ext(path) != ".svg" {
			return nil
		}

		// Read SVG file
		data, err := os.ReadFile(path)
		if err != nil {
			b.Fatal(err)
		}

		samples = append(samples, data)
		return nil
	})

	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()

	for b.Loop() {
		for _, sample := range samples {
			d, err := xmlparser.NewDocument(bytes.NewReader(sample))
			if err != nil {
				b.Fatal(err)
			}
			if err = d.ReplaceEntities(); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func TestComments(t *testing.T) {
	for _, comment := range []string{"<!---->", "<!-- a - b -->", "<!-->a-->", "<!--->a-->"} {
		_, err := xmlparser.NewDocument(bytes.NewReader([]byte("<svg>" + comment + "</svg>")))
		require.NoError(t, err, comment)
	}

	for _, comment := range []string{"<!-- a -- b -->", "<!-- a --->", "<!-- --!> -->"} {
		_, err := xmlparser.NewDocument(bytes.NewReader([]byte("<svg>" + comment + "</svg>")))
		require.ErrorAs(t, err, new(xmlparser.SyntaxError), comment)
	}
}

// TestDocumentLimits checks that small documents can't exhaust memory or stack.
// The payloads are big enough to exceed the limits but not to crash the tests.
func TestDocumentLimits(t *testing.T) {
	const (
		depth = 4096
		refs  = 1024
	)

	withEntity := func(value, body string) string {
		return `<!DOCTYPE svg [<!ENTITY p "` + value + `">]><svg>` + body + `</svg>`
	}

	nested := func(depth int) string {
		return strings.Repeat("<g>", depth) + strings.Repeat("</g>", depth)
	}

	text := strings.Repeat("A", 4096)

	tests := []struct {
		name  string
		in    string
		valid bool
	}{
		{name: "regular nesting", in: "<svg>" + nested(200) + "</svg>", valid: true},
		{name: "regular nesting in an entity", in: withEntity(nested(100), "<g>&p;</g>"), valid: true},
		{name: "regular expansion", in: withEntity(text, `<g id="&p;"/>&p;`), valid: true},

		{name: "nesting", in: "<svg>" + nested(depth) + "</svg>"},
		{name: "nesting in an entity", in: withEntity(nested(depth), "&p;")},
		{name: "nesting in a repeated entity", in: withEntity(strings.Repeat("<g>", 64), strings.Repeat("&p;", depth/64))},
		{name: "expansion in a text", in: withEntity(text, strings.Repeat("&p;", refs))},
		{name: "expansion in multiple texts", in: withEntity(text, strings.Repeat("<g>&p;</g>", refs))},
		{name: "expansion in an attribute", in: withEntity(text, `<g id="`+strings.Repeat("&p;", refs)+`"/>`)},
		{name: "expansion in multiple attributes", in: withEntity(text, strings.Repeat(`<g id="&p;"/>`, refs))},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := xmlparser.NewDocument(strings.NewReader(tt.in))
			if err == nil {
				err = doc.ReplaceEntities()
			}

			if tt.valid {
				require.NoError(t, err)
				return
			}

			// Don't use ErrorAs here: it's noisy when there is no error
			require.Error(t, err)
			require.ErrorAs(t, err, new(xmlparser.SyntaxError))
		})
	}
}

// TestDocumentEncoding checks that the encoding can be declared only once
func TestDocumentEncoding(t *testing.T) {
	const (
		latin1 = `<?xml version="1.0" encoding="ISO-8859-1"?>`
		utf8   = `<?xml version="1.0" encoding="UTF-8"?>`
	)

	tests := []struct {
		name  string
		in    string
		valid bool
	}{
		{name: "no encoding", in: `<?xml version="1.0"?><svg/>`, valid: true},
		{name: "single encoding", in: latin1 + "<svg/>", valid: true},
		{name: "BOM and encoding", in: "\xEF\xBB\xBF" + utf8 + "<svg/>", valid: true},
		{name: "encoding in another instruction", in: utf8 + `<?x encoding="UTF-8"?><svg/>`, valid: true},

		{name: "different encodings", in: latin1 + utf8 + "<svg/>"},
		{name: "different encodings, UTF-8 first", in: utf8 + latin1 + "<svg/>"},
		{name: "same encoding", in: utf8 + utf8 + "<svg/>"},
		{name: "second encoding inside an element", in: utf8 + "<svg>" + latin1 + "</svg>"},
		{name: "twice in one declaration", in: `<?xml encoding="UTF-8" encoding='ISO-8859-1'?><svg/>`},
		{
			// The closing ">" is outside of the entity, so the declaration is complete only after the expansion
			name: "second encoding in an entity",
			in:   utf8 + `<!DOCTYPE svg [<!ENTITY p "<?xml encoding='ISO-8859-1'?">]><svg>&p;></svg>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := xmlparser.NewDocument(strings.NewReader(tt.in))
			if err == nil {
				err = doc.ReplaceEntities()
			}

			if tt.valid {
				require.NoError(t, err)
				return
			}

			require.Error(t, err)
			require.ErrorAs(t, err, new(xmlparser.SyntaxError))
		})
	}
}
