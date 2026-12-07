package analyze

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"unicode/utf16"
)

func TestScanRequirementsEncodings(t *testing.T) {
	// CRLF, continuations, comments, and non-ASCII text must survive decoding.
	content := "# café 😀\r\nrequests==2.31.0\r\nhttpx>=0.27 \\\r\n --hash=sha256:abc\r\ndemo @ https://example.test/café.whl\r\n-r included.txt\r\n"
	included := "flask==3.0.0\r\n"
	encode := func(text string, order binary.AppendByteOrder, bom []byte) []byte {
		data := append([]byte(nil), bom...)
		for _, unit := range utf16.Encode([]rune(text)) {
			data = order.AppendUint16(data, unit)
		}
		return data
	}
	cases := []struct {
		name              string
		content, included []byte
	}{
		{"utf8", []byte(content), []byte(included)},
		{"utf16le", encode(content, binary.LittleEndian, []byte{0xff, 0xfe}), encode(included, binary.LittleEndian, []byte{0xff, 0xfe})},
		{"utf16be", encode(content, binary.BigEndian, []byte{0xfe, 0xff}), encode(included, binary.BigEndian, []byte{0xfe, 0xff})},
		{"utf8-includes-utf16", []byte(content), encode(included, binary.BigEndian, []byte{0xfe, 0xff})},
		{"utf16-includes-utf8", encode(content, binary.LittleEndian, []byte{0xff, 0xfe}), []byte(included)},
	}
	var want DependencySourceResult
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, data := range map[string][]byte{"requirements.txt": tc.content, "included.txt": tc.included} {
				if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			result, err := Scan(dir, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("sources = %+v", result.Sources)
			}
			got := result.Sources[0]
			if tc.name == "utf8" {
				if len(got.Dependencies) != 4 || got.Analysis.Extraction != ExtractionComplete {
					t.Fatalf("source = %+v", got)
				}
				want = got
			} else if !reflect.DeepEqual(got, want) {
				t.Fatalf("source = %+v, want %+v", got, want)
			}
		})
	}
}
