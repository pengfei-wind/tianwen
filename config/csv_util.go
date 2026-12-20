package config

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	xunicode "golang.org/x/text/encoding/unicode"
)

func decodeTabularBytes(raw []byte) (utf8Bytes []byte, hasUTF8BOM bool, nonStandard bool) {
	if len(raw) == 0 {
		return nil, false, true
	}

	if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
		decoder := xunicode.UTF16(xunicode.LittleEndian, xunicode.UseBOM).NewDecoder()
		if out, err := decoder.Bytes(raw); err == nil {
			return bytes.TrimPrefix(out, []byte{0xEF, 0xBB, 0xBF}), false, true
		}
	}
	if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
		decoder := xunicode.UTF16(xunicode.BigEndian, xunicode.UseBOM).NewDecoder()
		if out, err := decoder.Bytes(raw); err == nil {
			return bytes.TrimPrefix(out, []byte{0xEF, 0xBB, 0xBF}), false, true
		}
	}

	if bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		trimmed := raw[3:]
		if utf8.Valid(trimmed) {
			return trimmed, true, false
		}
	}

	if utf8.Valid(raw) {
		return raw, false, false
	}

	decoder := simplifiedchinese.GB18030.NewDecoder()
	if out, err := decoder.Bytes(raw); err == nil {
		return bytes.TrimPrefix(out, []byte{0xEF, 0xBB, 0xBF}), false, true
	}
	return raw, false, true
}

func isCanonicalCRLF(data []byte) bool {
	hasNewline := false
	for i := 0; i < len(data); i++ {
		if data[i] == '\r' {
			if i+1 >= len(data) || data[i+1] != '\n' {
				return false
			}
		} else if data[i] == '\n' {
			hasNewline = true
			if i == 0 || data[i-1] != '\r' {
				return false
			}
		}
	}
	return hasNewline
}

func detectCSVDelimiter(utf8Data []byte) rune {
	var firstLine string
	for _, line := range strings.Split(string(utf8Data), "\n") {
		trimmed := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if trimmed != "" {
			firstLine = trimmed
			break
		}
	}
	if firstLine == "" {
		return ','
	}

	var commaCnt, tabCnt, semiCnt int
	inQuotes := false
	for i := 0; i < len(firstLine); i++ {
		ch := firstLine[i]
		if ch == '"' {
			inQuotes = !inQuotes
			continue
		}
		if inQuotes {
			continue
		}
		switch ch {
		case ',':
			commaCnt++
		case '\t':
			tabCnt++
		case ';':
			semiCnt++
		}
	}

	best := ','
	bestCnt := commaCnt
	if tabCnt > bestCnt && tabCnt >= 2 {
		best = '\t'
		bestCnt = tabCnt
	}
	if semiCnt > bestCnt && semiCnt >= 2 {
		best = ';'
	}
	return best
}

// readTabularRecords 解析表格数据，兼容 UTF-8(含 BOM)、UTF-16 LE/BE、GB18030 及逗号/制表符/分号分隔
func readTabularRecords(raw []byte) (records [][]string, delimiter rune, isCanonical bool, err error) {
	utf8Data, hasUTF8BOM, nonStdEnc := decodeTabularBytes(raw)
	allCRLF := isCanonicalCRLF(utf8Data)

	normalized := strings.ReplaceAll(string(utf8Data), "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	delimiter = detectCSVDelimiter([]byte(normalized))
	isCanonical = hasUTF8BOM && !nonStdEnc && delimiter == ',' && allCRLF

	reader := csv.NewReader(strings.NewReader(normalized))
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1
	// 关闭 TrimLeadingSpace，防止制表符分隔时连续空列被当成前导空白吞掉导致列错位
	reader.TrimLeadingSpace = false
	reader.LazyQuotes = true

	for {
		rec, readErr := reader.Read()
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			var parseErr *csv.ParseError
			if errors.As(readErr, &parseErr) {
				log.Printf("[CSVConfig] skip malformed row at line %d: %v", parseErr.Line, readErr)
				continue
			}
			return nil, delimiter, isCanonical, readErr
		}
		hasContent := false
		for _, cell := range rec {
			if strings.TrimSpace(cell) != "" {
				hasContent = true
				break
			}
		}
		if hasContent {
			records = append(records, rec)
		}
	}

	return records, delimiter, isCanonical, nil
}

func cleanNumericString(raw string, stripPercent bool) string {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, "\ufeff\u3000 ")
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= '０' && r <= '９':
			b.WriteRune('0' + (r - '０'))
		case r == '．':
			b.WriteRune('.')
		case r == '－':
			b.WriteRune('-')
		case r == '＋':
			b.WriteRune('+')
		case r == ',' || r == '，' || r == '\u3000' || r == ' ':
			continue
		default:
			b.WriteRune(r)
		}
	}
	out := b.String()
	if stripPercent {
		out = strings.TrimSuffix(out, "%")
		out = strings.TrimSuffix(out, "％")
	}
	return out
}

func parseFlexibleInt64(raw string) (int64, bool) {
	s := cleanNumericString(raw, false)
	if s == "" {
		return 0, false
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		return v, true
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return int64(math.Round(f)), true
	}
	return 0, false
}

func parseFlexibleFloat64(raw string, stripPercent bool) (float64, bool) {
	s := cleanNumericString(raw, stripPercent)
	if s == "" {
		return 0, false
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return f, true
	}
	return 0, false
}

func atomicWriteFile(filePath string, data []byte) error {
	dir := filepath.Dir(filePath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	} else {
		dir = "."
	}
	tmpFile, err := os.CreateTemp(dir, filepath.Base(filePath)+".*.tmp")
	if err != nil {
		return os.WriteFile(filePath, data, 0644)
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return os.WriteFile(filePath, data, 0644)
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return os.WriteFile(filePath, data, 0644)
	}
	if err := os.Rename(tmpPath, filePath); err != nil {
		_ = os.Remove(tmpPath)
		return os.WriteFile(filePath, data, 0644)
	}
	return nil
}
