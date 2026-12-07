package textenc

import (
	"bytes"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

func TestDecodeEditableTextEncodings(t *testing.T) {
	gb, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("中文配置\nkey=值\n"))
	if err != nil {
		t.Fatal(err)
	}
	utf16le, err := unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM).NewEncoder().Bytes([]byte("中文 UTF-16"))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name     string
		data     []byte
		text     string
		encoding string
	}{
		{"utf8", []byte("plain 文本\n"), "plain 文本\n", textEncodingUTF8},
		{"utf8-bom", append([]byte{0xEF, 0xBB, 0xBF}, []byte("带 BOM")...), "带 BOM", textEncodingUTF8BOM},
		{"utf16le", append([]byte{0xFF, 0xFE}, utf16le...), "中文 UTF-16", textEncodingUTF16LE},
		{"gb18030", gb, "中文配置\nkey=值\n", textEncodingGB18030},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			text, enc, err := decodeEditableText(tc.data)
			if err != nil {
				t.Fatal(err)
			}
			if text != tc.text || enc != tc.encoding {
				t.Fatalf("got %q %q, want %q %q", text, enc, tc.text, tc.encoding)
			}
			round, err := encodeEditableText(text, enc)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(round, tc.data) {
				t.Fatalf("round trip changed bytes: %x != %x", round, tc.data)
			}
		})
	}
}

func TestDecodeEditableTextRejectsBinary(t *testing.T) {
	if _, _, err := decodeEditableText([]byte{0x7f, 0x45, 0x4c, 0x46, 0x00, 0x01}); err == nil {
		t.Fatal("binary data accepted")
	}
}
