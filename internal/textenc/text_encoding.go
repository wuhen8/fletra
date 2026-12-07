package textenc

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

// Text files on older Unix and Windows servers are not always UTF-8. The
// editor converts a small set of common encodings to UTF-8 for display and
// converts back on save, preserving the original byte encoding.
const (
	textEncodingUTF8    = "utf-8"
	textEncodingUTF8BOM = "utf-8-bom"
	textEncodingUTF16LE = "utf-16le"
	textEncodingUTF16BE = "utf-16be"
	textEncodingGB18030 = "gb18030"

	TextEncodingUTF8    = textEncodingUTF8
	TextEncodingUTF8BOM = textEncodingUTF8BOM
	TextEncodingUTF16LE = textEncodingUTF16LE
	TextEncodingUTF16BE = textEncodingUTF16BE
	TextEncodingGB18030 = textEncodingGB18030
)

var translate = func(source string) string {
	return source
}

// SetTranslator installs the application localizer for editor diagnostics.
func SetTranslator(fn func(string) string) {
	if fn != nil {
		translate = fn
	}
}

func DecodeEditableText(data []byte) (string, string, error) {
	return decodeEditableText(data)
}

func EncodeEditableText(text, encoding string) ([]byte, error) {
	return encodeEditableText(text, encoding)
}

func unsupportedTextEncodingError() error {
	return errors.New(translate("无法识别文本编码（支持 UTF-8、UTF-16、GB18030）"))
}

func decodeEditableText(data []byte) (string, string, error) {
	if len(data) >= 3 && bytes.Equal(data[:3], []byte{0xEF, 0xBB, 0xBF}) {
		body := data[3:]
		if !utf8.Valid(body) {
			return "", "", unsupportedTextEncodingError()
		}
		return string(body), textEncodingUTF8BOM, nil
	}
	if len(data) >= 2 && bytes.Equal(data[:2], []byte{0xFF, 0xFE}) {
		text, err := decodeUTF16(data[2:], unicode.LittleEndian)
		if err != nil {
			return "", "", err
		}
		return text, textEncodingUTF16LE, nil
	}
	if len(data) >= 2 && bytes.Equal(data[:2], []byte{0xFE, 0xFF}) {
		text, err := decodeUTF16(data[2:], unicode.BigEndian)
		if err != nil {
			return "", "", err
		}
		return text, textEncodingUTF16BE, nil
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", "", errors.New(translate("这是二进制文件，内置编辑器只支持文本"))
	}
	if utf8.Valid(data) {
		return string(data), textEncodingUTF8, nil
	}
	decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data)
	if err != nil || !utf8.Valid(decoded) || bytes.IndexByte(decoded, 0) >= 0 {
		return "", "", unsupportedTextEncodingError()
	}
	return string(decoded), textEncodingGB18030, nil
}

func decodeUTF16(data []byte, order unicode.Endianness) (string, error) {
	decoded, err := unicode.UTF16(order, unicode.IgnoreBOM).NewDecoder().Bytes(data)
	if err != nil || !utf8.Valid(decoded) || bytes.IndexByte(decoded, 0) >= 0 {
		return "", unsupportedTextEncodingError()
	}
	return string(decoded), nil
}

func encodeEditableText(text, encoding string) ([]byte, error) {
	switch encoding {
	case "", textEncodingUTF8:
		return []byte(text), nil
	case textEncodingUTF8BOM:
		return append([]byte{0xEF, 0xBB, 0xBF}, []byte(text)...), nil
	case textEncodingUTF16LE:
		body, err := unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM).NewEncoder().Bytes([]byte(text))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", translate("转换为 UTF-16LE 失败"), err)
		}
		return append([]byte{0xFF, 0xFE}, body...), nil
	case textEncodingUTF16BE:
		body, err := unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM).NewEncoder().Bytes([]byte(text))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", translate("转换为 UTF-16BE 失败"), err)
		}
		return append([]byte{0xFE, 0xFF}, body...), nil
	case textEncodingGB18030:
		body, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(text))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", translate("转换为 GB18030 失败"), err)
		}
		return body, nil
	default:
		return nil, errors.New(translate("未知文本编码：") + strings.TrimSpace(encoding))
	}
}

func textEncodingLabel(encoding string) string {
	switch encoding {
	case textEncodingUTF8BOM:
		return "UTF-8 BOM"
	case textEncodingUTF16LE:
		return "UTF-16 LE"
	case textEncodingUTF16BE:
		return "UTF-16 BE"
	case textEncodingGB18030:
		return "GB18030"
	default:
		return "UTF-8"
	}
}
