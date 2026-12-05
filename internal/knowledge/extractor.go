package knowledge

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
	"github.com/shridarpatil/whatomate/internal/models"
)

const (
	// MaxSourceFileBytes caps uploaded Knowledge Base documents at 10 MB.
	MaxSourceFileBytes = 10 * 1024 * 1024
	// MaxPDFPages caps PDF extraction to avoid pathological memory/CPU usage.
	MaxPDFPages = 200
)

var safeFileRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// FAQItem represents a single structured question/answer pair.
type FAQItem struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// ComputeSHA256 returns the lowercase hex SHA-256 digest of data.
func ComputeSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// SanitizeFilename strips directory paths and unsafe characters from a filename.
func SanitizeFilename(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == ".." {
		return "document"
	}
	cleaned := safeFileRe.ReplaceAllString(base, "_")
	cleaned = strings.Trim(cleaned, "._")
	if cleaned == "" {
		return "document"
	}
	if len(cleaned) > 180 {
		ext := filepath.Ext(cleaned)
		cleaned = cleaned[:180-len(ext)] + ext
	}
	return cleaned
}

// ValidateSourceFile validates file extension, size, and actual content bytes.
func ValidateSourceFile(filename, headerMIME string, data []byte) (ext string, detectedMIME string, err error) {
	if len(data) == 0 {
		return "", "", fmt.Errorf("uploaded file is empty")
	}
	if len(data) > MaxSourceFileBytes {
		return "", "", fmt.Errorf("file size exceeds %d MB limit", MaxSourceFileBytes/(1024*1024))
	}

	ext = strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	sniffed := http.DetectContentType(data)

	switch ext {
	case ".pdf":
		if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("%PDF-")) {
			return "", "", fmt.Errorf("file does not have a valid PDF signature")
		}
		return ".pdf", "application/pdf", nil

	case ".docx":
		if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
			return "", "", fmt.Errorf("file does not have a valid DOCX (ZIP) signature")
		}
		if !zipContainsEntry(data, "word/document.xml") {
			return "", "", fmt.Errorf("invalid DOCX archive: missing word/document.xml")
		}
		return ".docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", nil

	case ".txt":
		if !isLikelyText(data) {
			return "", "", fmt.Errorf("TXT file contains binary or invalid UTF-8 data (detected %s)", sniffed)
		}
		return ".txt", "text/plain; charset=utf-8", nil

	case ".md", ".markdown":
		if !isLikelyText(data) {
			return "", "", fmt.Errorf("Markdown file contains binary or invalid UTF-8 data")
		}
		return ".md", "text/markdown; charset=utf-8", nil

	case ".csv":
		if !isLikelyText(data) {
			return "", "", fmt.Errorf("CSV file contains binary or invalid UTF-8 data")
		}
		return ".csv", "text/csv; charset=utf-8", nil

	default:
		return "", "", fmt.Errorf("unsupported file extension %q (allowed: .pdf, .docx, .txt, .md, .csv)", ext)
	}
}

func isLikelyText(data []byte) bool {
	if bytes.IndexByte(data, 0) != -1 {
		return false
	}
	return utf8.Valid(data)
}

func zipContainsEntry(data []byte, target string) bool {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false
	}
	for _, f := range r.File {
		if f.Name == target {
			return true
		}
	}
	return false
}

// ExtractFileSections extracts normalized sections from supported V1 file types.
func ExtractFileSections(ext, fallbackTitle string, data []byte) ([]ExtractedSection, error) {
	switch strings.ToLower(ext) {
	case ".txt":
		return splitMarkdownSections(fallbackTitle, string(data)), nil
	case ".md", ".markdown":
		return splitMarkdownSections(fallbackTitle, string(data)), nil
	case ".csv":
		return extractCSVSections(fallbackTitle, data)
	case ".docx":
		return extractDOCXSections(fallbackTitle, data)
	case ".pdf":
		return extractPDFSections(fallbackTitle, data)
	default:
		return nil, fmt.Errorf("unsupported file extension %q", ext)
	}
}

// ExtractManualSections converts manual text or FAQ content into sections.
func ExtractManualSections(title, sourceType, rawContent string) ([]ExtractedSection, error) {
	trimmed := strings.TrimSpace(rawContent)
	if trimmed == "" {
		return nil, fmt.Errorf("content is empty")
	}

	if sourceType == models.KBSourceTypeFAQ {
		// Accept JSON array of {question, answer} pairs if stored that way.
		if strings.HasPrefix(trimmed, "[") {
			var items []FAQItem
			if err := json.Unmarshal([]byte(trimmed), &items); err == nil && len(items) > 0 {
				var sections []ExtractedSection
				for i, item := range items {
					q := strings.TrimSpace(item.Question)
					a := strings.TrimSpace(item.Answer)
					if q == "" || a == "" {
						continue
					}
					sections = append(sections, ExtractedSection{
						Heading: title,
						Content: fmt.Sprintf("Q: %s\nA: %s", q, a),
						Atomic:  true,
						Metadata: map[string]any{
							"faq_index": i,
							"question":  q,
						},
					})
				}
				if len(sections) == 0 {
					return nil, fmt.Errorf("no valid FAQ pairs found")
				}
				return sections, nil
			}
		}
		return splitFAQTextSections(title, trimmed), nil
	}

	sections := splitMarkdownSections(title, trimmed)
	if len(sections) == 0 {
		return nil, fmt.Errorf("no extractable text content")
	}
	return sections, nil
}

func splitMarkdownSections(defaultHeading, raw string) []ExtractedSection {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	lines := strings.Split(norm, "\n")

	var sections []ExtractedSection
	currentHeading := defaultHeading
	var buf []string

	flush := func() {
		body := normalizeWhitespace(strings.Join(buf, "\n"))
		buf = nil
		if body == "" {
			return
		}
		sections = append(sections, ExtractedSection{
			Heading: currentHeading,
			Content: body,
		})
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			headingText := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			if headingText != "" {
				flush()
				currentHeading = headingText
				continue
			}
		}
		buf = append(buf, line)
	}
	flush()
	return sections
}

func splitFAQTextSections(defaultHeading, raw string) []ExtractedSection {
	blocks := strings.Split(normalizeWhitespace(raw), "\n\n")
	sections := make([]ExtractedSection, 0, len(blocks))
	for i, blk := range blocks {
		blk = strings.TrimSpace(blk)
		if blk == "" {
			continue
		}
		sections = append(sections, ExtractedSection{
			Heading:  defaultHeading,
			Content:  blk,
			Atomic:   true,
			Metadata: map[string]any{"faq_index": i},
		})
	}
	return sections
}

func extractCSVSections(title string, data []byte) ([]ExtractedSection, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse CSV: %w", err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("CSV contains no rows")
	}

	headers := rows[0]
	dataRows := rows[1:]
	if len(dataRows) == 0 {
		// Single-row CSV: index headers as plain row.
		return []ExtractedSection{{
			Heading: title,
			Content: strings.Join(headers, " | "),
		}}, nil
	}

	const rowsPerSection = 10
	var sections []ExtractedSection
	for start := 0; start < len(dataRows); start += rowsPerSection {
		end := start + rowsPerSection
		if end > len(dataRows) {
			end = len(dataRows)
		}
		var lines []string
		for rIdx := start; rIdx < end; rIdx++ {
			row := dataRows[rIdx]
			var cols []string
			for cIdx, val := range row {
				val = strings.TrimSpace(val)
				if val == "" {
					continue
				}
				colName := fmt.Sprintf("col_%d", cIdx+1)
				if cIdx < len(headers) && strings.TrimSpace(headers[cIdx]) != "" {
					colName = strings.TrimSpace(headers[cIdx])
				}
				cols = append(cols, fmt.Sprintf("%s: %s", colName, val))
			}
			if len(cols) > 0 {
				lines = append(lines, strings.Join(cols, " | "))
			}
		}
		if len(lines) > 0 {
			sections = append(sections, ExtractedSection{
				Heading:  title,
				Content:  strings.Join(lines, "\n"),
				Metadata: map[string]any{"row_start": start + 1, "row_end": end},
			})
		}
	}
	if len(sections) == 0 {
		return nil, fmt.Errorf("CSV contains no non-empty rows")
	}
	return sections, nil
}

func extractDOCXSections(title string, data []byte) ([]ExtractedSection, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open DOCX archive: %w", err)
	}

	var docFile *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docFile = f
			break
		}
	}
	if docFile == nil {
		return nil, fmt.Errorf("missing word/document.xml in DOCX")
	}

	rc, err := docFile.Open()
	if err != nil {
		return nil, fmt.Errorf("open word/document.xml: %w", err)
	}
	defer func() { _ = rc.Close() }()

	xmlBytes, err := io.ReadAll(io.LimitReader(rc, 25*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("read word/document.xml: %w", err)
	}

	paragraphs, err := parseDOCXParagraphs(xmlBytes)
	if err != nil {
		return nil, err
	}
	content := normalizeWhitespace(strings.Join(paragraphs, "\n\n"))
	if content == "" {
		return nil, fmt.Errorf("DOCX contains no extractable text")
	}
	return []ExtractedSection{{Heading: title, Content: content}}, nil
}

func parseDOCXParagraphs(xmlBytes []byte) ([]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(xmlBytes))
	var paragraphs []string
	var cur strings.Builder
	inPara := false
	inText := false

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parse DOCX XML: %w", err)
		}

		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "p":
				inPara = true
				cur.Reset()
			case "t":
				if inPara {
					inText = true
				}
			case "tab":
				if inPara {
					cur.WriteByte(' ')
				}
			case "br":
				if inPara {
					cur.WriteByte('\n')
				}
			}
		case xml.EndElement:
			switch el.Name.Local {
			case "t":
				inText = false
			case "p":
				if inPara {
					line := strings.TrimSpace(cur.String())
					if line != "" {
						paragraphs = append(paragraphs, line)
					}
					inPara = false
				}
			}
		case xml.CharData:
			if inPara && inText {
				cur.Write(el)
			}
		}
	}
	return paragraphs, nil
}

func extractPDFSections(title string, data []byte) (sections []ExtractedSection, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("failed to parse PDF: %v", r)
		}
	}()

	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open PDF: %w", err)
	}

	numPages := reader.NumPage()
	if numPages > MaxPDFPages {
		return nil, fmt.Errorf("PDF exceeds maximum page limit (%d pages > %d)", numPages, MaxPDFPages)
	}

	for pageNum := 1; pageNum <= numPages; pageNum++ {
		page := reader.Page(pageNum)
		if page.V.IsNull() {
			continue
		}
		text, pageErr := page.GetPlainText(nil)
		if pageErr != nil {
			continue
		}
		cleaned := normalizeWhitespace(text)
		if cleaned == "" {
			continue
		}
		sections = append(sections, ExtractedSection{
			Heading:  title,
			Content:  cleaned,
			Metadata: map[string]any{"page": pageNum},
		})
	}

	if len(sections) == 0 {
		return nil, fmt.Errorf("PDF contains no extractable text (scanned image PDFs without OCR are not supported)")
	}
	return sections, nil
}
