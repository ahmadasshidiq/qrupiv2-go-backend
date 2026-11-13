package quizimports

import (
	"context"
	"encoding/xml"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const minScannedPageChars = 25

type pdfDocument struct {
	Pages []pdfPage `xml:"page"`
}

type pdfPage struct {
	Number int        `xml:"number,attr"`
	Width  float64    `xml:"width,attr"`
	Height float64    `xml:"height,attr"`
	Images []pdfImage `xml:"image"`
	Texts  []pdfText  `xml:"text"`
}

type pdfImage struct {
	Top    float64 `xml:"top,attr"`
	Left   float64 `xml:"left,attr"`
	Width  float64 `xml:"width,attr"`
	Height float64 `xml:"height,attr"`
	Src    string  `xml:"src,attr"`
}

type pdfText struct {
	Top    float64 `xml:"top,attr"`
	Left   float64 `xml:"left,attr"`
	Width  float64 `xml:"width,attr"`
	Height float64 `xml:"height,attr"`
	Inner  string  `xml:",innerxml"`
}

type positionedLine struct {
	Top       float64
	Text      string
	ImagePath string
}

var xmlTagPattern = regexp.MustCompile(`<[^>]+>`)

// extractPDF reads a PDF page by page. Pages with a real text layer are read directly
// (free and exact), pages without one (scans) are rendered and sent through OCR.
func (s *QuizImportService) extractPDF(ctx context.Context, pdfPath, workDir string, result *ImportResultDTO) ([]contentLine, error) {
	xmlDir := filepath.Join(workDir, "xml-"+filepath.Base(pdfPath))
	if err := os.MkdirAll(xmlDir, 0o700); err != nil {
		return nil, err
	}
	prefix := filepath.Join(xmlDir, "doc")
	if _, err := runTool(ctx, "pdftohtml", "-xml", "-q", "-nodrm", "-fmt", "png", "-zoom", "1.5", pdfPath, prefix); err != nil {
		return nil, fmt.Errorf("PDF tidak dapat dibaca: %w", err)
	}
	raw, err := os.ReadFile(prefix + ".xml")
	if err != nil {
		return nil, fmt.Errorf("PDF tidak dapat dibaca: %w", err)
	}
	var doc pdfDocument
	decoder := xml.NewDecoder(strings.NewReader(string(raw)))
	decoder.Strict = false
	decoder.AutoClose = xml.HTMLAutoClose
	decoder.Entity = xml.HTMLEntity
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("struktur PDF tidak dikenali: %w", err)
	}
	if len(doc.Pages) > maxPDFPages {
		return nil, fmt.Errorf("maksimal %d halaman per PDF", maxPDFPages)
	}

	var lines []contentLine
	for _, page := range doc.Pages {
		result.TotalPages++
		if pageTextLength(page) < minScannedPageChars {
			result.OCRPages++
			pageImage := filepath.Join(xmlDir, "page-"+strconv.Itoa(page.Number))
			if _, err := runTool(ctx, "pdftoppm", "-r", "300", "-f", strconv.Itoa(page.Number), "-l", strconv.Itoa(page.Number), "-png", "-singlefile", pdfPath, pageImage); err != nil {
				result.Warnings = append(result.Warnings, fmt.Sprintf("Halaman %d gagal dirender untuk OCR.", page.Number))
				continue
			}
			ocrLines, err := s.ocrImage(ctx, pageImage+".png", workDir)
			if err != nil {
				result.Warnings = append(result.Warnings, fmt.Sprintf("Halaman %d gagal dibaca OCR: %v", page.Number, err))
				continue
			}
			lines = append(lines, ocrLines...)
			continue
		}
		lines = append(lines, textLayerLines(page, xmlDir)...)
	}
	return lines, nil
}

func pageTextLength(page pdfPage) int {
	total := 0
	for _, text := range page.Texts {
		total += len(strings.TrimSpace(cleanXMLText(text.Inner)))
	}
	return total
}

func cleanXMLText(inner string) string {
	return html.UnescapeString(xmlTagPattern.ReplaceAllString(inner, ""))
}

func textLayerLines(page pdfPage, xmlDir string) []contentLine {
	texts := make([]pdfText, 0, len(page.Texts))
	for _, text := range page.Texts {
		if strings.TrimSpace(cleanXMLText(text.Inner)) != "" {
			texts = append(texts, text)
		}
	}
	sort.SliceStable(texts, func(i, j int) bool {
		if abs(texts[i].Top-texts[j].Top) > 3 {
			return texts[i].Top < texts[j].Top
		}
		return texts[i].Left < texts[j].Left
	})

	var positioned []positionedLine
	for i := 0; i < len(texts); {
		lineTop := texts[i].Top
		tolerance := maxFloat(3, texts[i].Height*0.4)
		j := i
		for j < len(texts) && abs(texts[j].Top-lineTop) <= tolerance {
			j++
		}
		group := append([]pdfText(nil), texts[i:j]...)
		sort.SliceStable(group, func(a, b int) bool { return group[a].Left < group[b].Left })
		var builder strings.Builder
		for index, text := range group {
			if index > 0 {
				previous := group[index-1]
				if text.Left-(previous.Left+previous.Width) > 1.5 {
					builder.WriteString(" ")
				}
			}
			builder.WriteString(cleanXMLText(text.Inner))
		}
		positioned = append(positioned, positionedLine{Top: lineTop, Text: builder.String()})
		i = j
	}

	pageArea := page.Width * page.Height
	for _, img := range page.Images {
		if img.Width < 40 || img.Height < 40 || (pageArea > 0 && img.Width*img.Height > pageArea*0.85) {
			continue
		}
		path := filepath.Join(xmlDir, filepath.Base(img.Src))
		if _, err := os.Stat(path); err != nil {
			continue
		}
		positioned = append(positioned, positionedLine{Top: img.Top, ImagePath: path})
	}
	return sortPositioned(positioned)
}

func sortPositioned(positioned []positionedLine) []contentLine {
	sort.SliceStable(positioned, func(i, j int) bool { return positioned[i].Top < positioned[j].Top })
	lines := make([]contentLine, 0, len(positioned))
	for _, line := range positioned {
		lines = append(lines, contentLine{Text: line.Text, ImagePath: line.ImagePath})
	}
	return lines
}

func abs(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
