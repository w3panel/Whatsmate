package knowledge

import (
	"strings"
	"unicode/utf8"
)

// ExtractedSection represents a logically grouped slice of extracted text
// (e.g., a Markdown heading block, a PDF page/section, or a single FAQ entry).
type ExtractedSection struct {
	Heading  string
	Content  string
	Atomic   bool // Keep intact whenever its rune length <= chunkSize (e.g. FAQ pairs)
	Metadata map[string]any
}

// TextChunk represents a bounded chunk ready for indexing and embedding.
type TextChunk struct {
	ChunkIndex int
	Heading    string
	Content    string
	TokenCount int
	Metadata   map[string]any
}

// EstimateTokens approximates token count (~4 chars per token).
func EstimateTokens(s string) int {
	n := utf8.RuneCountInString(strings.TrimSpace(s))
	if n == 0 {
		return 0
	}
	return (n + 3) / 4
}

// ChunkSections deterministically splits extracted sections into bounded,
// overlapping chunks while preserving headings and atomic FAQ/table blocks.
func ChunkSections(sections []ExtractedSection, chunkSize, chunkOverlap int) []TextChunk {
	if chunkSize <= 0 {
		chunkSize = 800
	}
	if chunkOverlap < 0 {
		chunkOverlap = 0
	}
	if chunkOverlap >= chunkSize {
		chunkOverlap = chunkSize / 4
	}

	var chunks []TextChunk
	idx := 0

	for _, sec := range sections {
		text := normalizeWhitespace(sec.Content)
		if text == "" {
			continue
		}

		if sec.Atomic && utf8.RuneCountInString(text) <= chunkSize {
			chunks = append(chunks, TextChunk{
				ChunkIndex: idx,
				Heading:    sec.Heading,
				Content:    text,
				TokenCount: EstimateTokens(text),
				Metadata:   cloneMetadata(sec.Metadata),
			})
			idx++
			continue
		}

		parts := splitTextRecursive(text, chunkSize, chunkOverlap)
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			chunks = append(chunks, TextChunk{
				ChunkIndex: idx,
				Heading:    sec.Heading,
				Content:    part,
				TokenCount: EstimateTokens(part),
				Metadata:   cloneMetadata(sec.Metadata),
			})
			idx++
		}
	}

	return chunks
}

func splitTextRecursive(text string, chunkSize, overlap int) []string {
	if utf8.RuneCountInString(text) <= chunkSize {
		return []string{text}
	}

	paragraphs := strings.Split(text, "\n\n")
	var out []string
	var buf strings.Builder

	flush := func() {
		s := strings.TrimSpace(buf.String())
		if s != "" {
			out = append(out, s)
		}
		buf.Reset()
	}

	for _, para := range paragraphs {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}

		// If a single paragraph exceeds chunkSize, flush buffer and split by sentences/words.
		if utf8.RuneCountInString(para) > chunkSize {
			flush()
			out = append(out, splitOversizedBlock(para, chunkSize, overlap)...)
			continue
		}

		candidateLen := utf8.RuneCountInString(para)
		if buf.Len() > 0 {
			candidateLen += utf8.RuneCountInString(buf.String()) + 2
		}

		if candidateLen <= chunkSize {
			if buf.Len() > 0 {
				buf.WriteString("\n\n")
			}
			buf.WriteString(para)
			continue
		}

		prev := strings.TrimSpace(buf.String())
		flush()
		if overlap > 0 && prev != "" {
			tail := runeTail(prev, overlap)
			if tail != "" && utf8.RuneCountInString(tail)+2+utf8.RuneCountInString(para) <= chunkSize {
				buf.WriteString(tail)
				buf.WriteString("\n\n")
			}
		}
		buf.WriteString(para)
	}

	flush()
	return out
}

func splitOversizedBlock(block string, chunkSize, overlap int) []string {
	runes := []rune(block)
	if len(runes) <= chunkSize {
		return []string{block}
	}

	step := chunkSize - overlap
	if step <= 0 {
		step = chunkSize
	}

	var parts []string
	for start := 0; start < len(runes); start += step {
		end := start + chunkSize
		if end > len(runes) {
			end = len(runes)
		} else {
			// Prefer breaking on a sentence or whitespace boundary near the end.
			end = findSplitBoundary(runes, start, end)
		}

		part := strings.TrimSpace(string(runes[start:end]))
		if part != "" {
			parts = append(parts, part)
		}
		if end == len(runes) {
			break
		}
		if end-overlap > start {
			// Advance relative to the actual split end so overlap stays consistent.
			start = end - overlap - step
		}
	}
	return parts
}

func findSplitBoundary(runes []rune, start, end int) int {
	minBound := start + (end-start)/2
	for i := end; i > minBound; i-- {
		if runes[i-1] == '.' || runes[i-1] == '!' || runes[i-1] == '?' || runes[i-1] == '\n' {
			return i
		}
	}
	for i := end; i > minBound; i-- {
		if runes[i-1] == ' ' || runes[i-1] == '\t' {
			return i
		}
	}
	return end
}

func runeTail(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	tail := runes[len(runes)-maxRunes:]
	// Advance to next word boundary to avoid starting mid-word when possible.
	for i, r := range tail {
		if r == ' ' || r == '\n' {
			if i+1 < len(tail) {
				return strings.TrimSpace(string(tail[i+1:]))
			}
		}
	}
	return strings.TrimSpace(string(tail))
}

func normalizeWhitespace(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	cleaned := make([]string, 0, len(lines))
	blankCount := 0
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			blankCount++
			if blankCount <= 1 {
				cleaned = append(cleaned, "")
			}
			continue
		}
		blankCount = 0
		cleaned = append(cleaned, trimmed)
	}
	return strings.TrimSpace(strings.Join(cleaned, "\n"))
}

func cloneMetadata(m map[string]any) map[string]any {
	if len(m) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
