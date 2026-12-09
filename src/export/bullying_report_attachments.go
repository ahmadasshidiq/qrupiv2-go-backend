package export

import (
	"bytes"
	"clasenna-go-backend/libs/stores"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"os"
	"path"
	"strings"

	"github.com/jung-kurt/gofpdf"
)

const maxPdfImageBytes = 10 << 20

// reportAttachment is one file listed in the PDF appendix, numbered L1, L2, ...
type reportAttachment struct {
	Code    string
	Caption string
	URL     string
}

type attachmentIndex struct{ items []reportAttachment }

// add registers urls under caption and returns their codes for in-text references.
func (index *attachmentIndex) add(caption string, urls []string) []string {
	codes := make([]string, 0, len(urls))
	for i, url := range urls {
		code := fmt.Sprintf("L%d", len(index.items)+1)
		label := caption
		if len(urls) > 1 {
			label = fmt.Sprintf("%s (%d)", caption, i+1)
		}
		index.items = append(index.items, reportAttachment{Code: code, Caption: label, URL: url})
		codes = append(codes, code)
	}
	return codes
}

func attachmentKindOf(url string) string {
	switch strings.ToLower(path.Ext(strings.SplitN(url, "?", 2)[0])) {
	case ".mp4", ".mov", ".webm", ".mkv", ".avi", ".3gp":
		return "Video"
	case ".pdf", ".doc", ".docx":
		return "Dokumen"
	default:
		return "Foto"
	}
}

// pdfJPEG downloads an image from MinIO and re-encodes it as JPEG, which gofpdf always supports.
func pdfJPEG(url string) ([]byte, float64, error) {
	raw, err := stores.DownloadMinioFile(os.Getenv("MINIO_PRODUCT_BUCKET"), url, maxPdfImageBytes)
	if err != nil {
		return nil, 0, err
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, err
	}
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, img, &jpeg.Options{Quality: 80}); err != nil {
		return nil, 0, err
	}
	bounds := img.Bounds()
	return buffer.Bytes(), float64(bounds.Dy()) / float64(bounds.Dx()), nil
}

// renderAttachments appends the "Lampiran" pages: photos are embedded two per row,
// videos and documents (or photos that fail to load) are listed with a link.
func renderAttachments(pdf *gofpdf.Fpdf, tr func(string) string, content float64, items []reportAttachment) {
	if len(items) == 0 {
		return
	}
	pdf.AddPage()
	pdf.SetFont("Arial", "B", 13)
	pdf.SetTextColor(28, 69, 158)
	pdf.CellFormat(0, 8, tr("Lampiran"), "B", 1, "L", false, 0, "")
	pdf.Ln(3)

	const gap, captionH, maxImageH = 6.0, 6.0, 80.0
	cellW := (content - gap) / 2
	left, _, _, bottom := pdf.GetMargins()
	_, pageH := pdf.GetPageSize()
	column, rowTop, rowHeight := 0, pdf.GetY(), 0.0
	links := []reportAttachment{}

	for _, item := range items {
		if attachmentKindOf(item.URL) != "Foto" {
			links = append(links, item)
			continue
		}
		data, ratio, err := pdfJPEG(item.URL)
		if err != nil {
			links = append(links, item)
			continue
		}
		imageW, imageH := cellW, cellW*ratio
		if imageH > maxImageH {
			imageW, imageH = maxImageH/ratio, maxImageH
		}
		if column == 0 && rowTop+captionH+imageH > pageH-bottom-12 {
			pdf.AddPage()
			rowTop = pdf.GetY()
		}
		x := left + float64(column)*(cellW+gap)
		pdf.SetXY(x, rowTop)
		pdf.SetFont("Arial", "B", 9)
		pdf.SetTextColor(30, 30, 30)
		pdf.CellFormat(cellW, captionH, tr(item.Code+" - "+item.Caption), "", 0, "L", false, 0, "")
		name := "attachment-" + item.Code
		pdf.RegisterImageOptionsReader(name, gofpdf.ImageOptions{ImageType: "JPG"}, bytes.NewReader(data))
		pdf.ImageOptions(name, x, rowTop+captionH, imageW, imageH, false, gofpdf.ImageOptions{ImageType: "JPG"}, 0, item.URL)
		rowHeight = max(rowHeight, captionH+imageH)
		if column == 1 {
			column, rowTop, rowHeight = 0, rowTop+rowHeight+gap, 0
		} else {
			column = 1
		}
	}
	pdf.SetXY(left, rowTop+rowHeight+gap)

	if len(links) == 0 {
		return
	}
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(30, 30, 30)
	pdf.CellFormat(0, 7, tr("Video dan dokumen"), "", 1, "L", false, 0, "")
	for _, item := range links {
		pdf.SetFont("Arial", "", 10)
		pdf.SetTextColor(30, 30, 30)
		pdf.CellFormat(content*0.65, 6, tr(fmt.Sprintf("%s - %s (%s)", item.Code, item.Caption, attachmentKindOf(item.URL))), "", 0, "L", false, 0, "")
		pdf.SetTextColor(28, 69, 158)
		pdf.CellFormat(content*0.35, 6, tr("Buka file"), "", 1, "R", false, 0, item.URL)
	}
	pdf.SetTextColor(30, 30, 30)
}
