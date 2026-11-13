package quizimports

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"

	_ "image/jpeg"

	"github.com/google/uuid"
)

const (
	darkPixelThreshold = 140
	minFigureSize      = 80
	figureMergeGap     = 25
	figurePadding      = 12
)

type ocrLine struct {
	Text                     string
	Left, Top, Right, Bottom int
	Confidence               float64
}

var (
	ocrLanguageOnce sync.Once
	ocrLanguage     = "eng"
)

// detectOCRLanguage prefers Indonesian + English when the "ind" traineddata is installed.
func detectOCRLanguage(ctx context.Context) string {
	ocrLanguageOnce.Do(func() {
		output, err := runTool(ctx, "tesseract", "--list-langs")
		if err != nil {
			return
		}
		for _, lang := range strings.Fields(output) {
			if lang == "ind" {
				ocrLanguage = "ind+eng"
				return
			}
		}
	})
	return ocrLanguage
}

// ocrImage reads a scanned page or photo with Tesseract and returns text lines plus
// cropped figures (diagrams/pictures) in reading order.
func (s *QuizImportService) ocrImage(ctx context.Context, imagePath, workDir string) ([]contentLine, error) {
	tsv, err := runTool(ctx, "tesseract", imagePath, "stdout", "-l", detectOCRLanguage(ctx), "--psm", "4", "tsv")
	if err != nil {
		return nil, err
	}
	lines := parseTesseractTSV(tsv)

	file, err := os.Open(imagePath)
	if err != nil {
		return nil, err
	}
	decoded, _, err := image.Decode(file)
	file.Close()
	if err != nil {
		return toContentLines(lines), nil
	}
	gray := image.NewGray(decoded.Bounds())
	draw.Draw(gray, gray.Bounds(), decoded, decoded.Bounds().Min, draw.Src)

	figures := detectFigures(gray, lines)
	var positioned []positionedLine
	for _, figure := range figures {
		path := filepath.Join(workDir, "figure-"+uuid.NewString()+".png")
		if err := saveCrop(gray, figure, path); err == nil {
			positioned = append(positioned, positionedLine{Top: float64(figure.Min.Y), ImagePath: path})
		}
	}
	for _, line := range lines {
		if insideAny(line, figures) {
			continue
		}
		positioned = append(positioned, positionedLine{Top: float64(line.Top), Text: line.Text})
	}
	return sortPositioned(positioned), nil
}

func toContentLines(lines []ocrLine) []contentLine {
	result := make([]contentLine, 0, len(lines))
	for _, line := range lines {
		result = append(result, contentLine{Text: line.Text})
	}
	return result
}

func parseTesseractTSV(tsv string) []ocrLine {
	type lineKey struct{ block, paragraph, line int }
	grouped := map[lineKey]*ocrLine{}
	confidenceSum := map[lineKey]float64{}
	wordCount := map[lineKey]int{}
	var order []lineKey

	for index, row := range strings.Split(tsv, "\n") {
		if index == 0 {
			continue
		}
		cols := strings.Split(row, "\t")
		if len(cols) < 12 || cols[0] != "5" {
			continue
		}
		word := strings.TrimSpace(cols[11])
		confidence, _ := strconv.ParseFloat(cols[10], 64)
		if word == "" || (confidence < 30 && !hasLetterOrDigit(word)) {
			continue
		}
		block, _ := strconv.Atoi(cols[2])
		paragraph, _ := strconv.Atoi(cols[3])
		lineNumber, _ := strconv.Atoi(cols[4])
		left, _ := strconv.Atoi(cols[6])
		top, _ := strconv.Atoi(cols[7])
		width, _ := strconv.Atoi(cols[8])
		height, _ := strconv.Atoi(cols[9])

		key := lineKey{block, paragraph, lineNumber}
		current, ok := grouped[key]
		if !ok {
			current = &ocrLine{Left: left, Top: top, Right: left + width, Bottom: top + height}
			grouped[key] = current
			order = append(order, key)
		} else {
			current.Text += " "
			current.Left = min(current.Left, left)
			current.Top = min(current.Top, top)
			current.Right = max(current.Right, left+width)
			current.Bottom = max(current.Bottom, top+height)
		}
		current.Text += word
		confidenceSum[key] += confidence
		wordCount[key]++
	}

	lines := make([]ocrLine, 0, len(order))
	for _, key := range order {
		line := grouped[key]
		line.Confidence = confidenceSum[key] / float64(wordCount[key])
		lines = append(lines, *line)
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].Top < lines[j].Top })
	return lines
}

// detectFigures finds non-text ink regions (pictures, diagrams, tables) by scanning
// for dark pixels that are not covered by any confidently recognised text line.
func detectFigures(gray *image.Gray, lines []ocrLine) []image.Rectangle {
	bounds := gray.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width == 0 || height == 0 {
		return nil
	}
	textMask := make([]bool, width*height)
	for _, line := range lines {
		if line.Confidence < 30 {
			continue
		}
		for y := max(0, line.Top-4); y < min(height, line.Bottom+4); y++ {
			for x := max(0, line.Left-4); x < min(width, line.Right+4); x++ {
				textMask[y*width+x] = true
			}
		}
	}
	isInk := func(x, y int) bool {
		return !textMask[y*width+x] && gray.Pix[y*gray.Stride+x] < darkPixelThreshold
	}

	minRowInk := max(8, width/250)
	var runs [][2]int
	start, lastInk := -1, -1
	for y := 0; y < height; y++ {
		ink := 0
		for x := 0; x < width; x++ {
			if isInk(x, y) {
				ink++
			}
		}
		if ink < minRowInk {
			continue
		}
		if start >= 0 && y-lastInk > figureMergeGap {
			runs = append(runs, [2]int{start, lastInk})
			start = -1
		}
		if start < 0 {
			start = y
		}
		lastInk = y
	}
	if start >= 0 {
		runs = append(runs, [2]int{start, lastInk})
	}

	var figures []image.Rectangle
	for _, run := range runs {
		runHeight := run[1] - run[0] + 1
		if runHeight < minFigureSize || runHeight > height*8/10 {
			continue
		}
		left, right := width, -1
		for x := 0; x < width; x++ {
			ink := 0
			for y := run[0]; y <= run[1]; y++ {
				if isInk(x, y) {
					ink++
				}
			}
			if ink > 2 {
				left = min(left, x)
				right = max(right, x)
			}
		}
		if right-left+1 < minFigureSize || right-left+1 > width*95/100 {
			continue
		}
		figures = append(figures, image.Rect(
			max(0, left-figurePadding), max(0, run[0]-figurePadding),
			min(width, right+figurePadding), min(height, run[1]+figurePadding),
		).Add(bounds.Min))
	}
	return figures
}

func insideAny(line ocrLine, figures []image.Rectangle) bool {
	center := image.Pt((line.Left+line.Right)/2, (line.Top+line.Bottom)/2)
	for _, figure := range figures {
		if center.In(figure) {
			return true
		}
	}
	return false
}

func saveCrop(gray *image.Gray, area image.Rectangle, path string) error {
	cropped := gray.SubImage(area)
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := png.Encode(file, cropped); err != nil {
		return fmt.Errorf("encode figure: %w", err)
	}
	return nil
}

func hasLetterOrDigit(value string) bool {
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}
