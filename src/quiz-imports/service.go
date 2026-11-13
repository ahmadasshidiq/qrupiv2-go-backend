package quizimports

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"clasenna-go-backend/libs/stores"
)

const (
	maxImportFiles    = 20
	maxImportFileSize = 20 << 20
	maxPDFPages       = 30
	importTimeout     = 4 * time.Minute
	toolTimeout       = 90 * time.Second
)

var supportedExtensions = map[string]bool{".pdf": true, ".jpg": true, ".jpeg": true, ".png": true}

type QuizImportService struct {
	// slots limits concurrent imports because OCR is CPU heavy.
	slots chan struct{}
}

func NewQuizImportService() *QuizImportService {
	return &QuizImportService{slots: make(chan struct{}, 2)}
}

func (s *QuizImportService) importQuestions(parent context.Context, files []*multipart.FileHeader, defaultPoints int) (*ImportResultDTO, error) {
	if len(files) == 0 {
		return nil, errors.New("file is required")
	}
	if len(files) > maxImportFiles {
		return nil, fmt.Errorf("maksimal %d file per import", maxImportFiles)
	}
	for _, header := range files {
		if !supportedExtensions[strings.ToLower(filepath.Ext(header.Filename))] {
			return nil, fmt.Errorf("format file %s tidak didukung, gunakan PDF, JPG, atau PNG", header.Filename)
		}
		if header.Size > maxImportFileSize {
			return nil, fmt.Errorf("ukuran file %s melebihi 20MB", header.Filename)
		}
	}

	ctx, cancel := context.WithTimeout(parent, importTimeout)
	defer cancel()
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return nil, errors.New("server sedang memproses import lain, silakan coba lagi")
	}

	workDir, err := os.MkdirTemp("", "qrupi-quiz-import-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(workDir)

	result := &ImportResultDTO{Questions: []ImportedQuestion{}, Warnings: []string{}}
	var lines []contentLine
	for index, header := range files {
		path, err := saveUpload(header, workDir, index)
		if err != nil {
			return nil, err
		}
		var fileLines []contentLine
		if strings.EqualFold(filepath.Ext(path), ".pdf") {
			fileLines, err = s.extractPDF(ctx, path, workDir, result)
		} else {
			result.TotalPages++
			result.OCRPages++
			fileLines, err = s.ocrImage(ctx, path, workDir)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", header.Filename, err)
		}
		lines = append(lines, fileLines...)
	}

	questions, warnings, images := parseQuestions(lines, defaultPoints)
	result.Warnings = append(result.Warnings, warnings...)
	if len(questions) == 0 {
		result.Warnings = append(result.Warnings, "Tidak ada soal bernomor yang terdeteksi. Pastikan soal diawali nomor seperti \"1.\" dan pilihan seperti \"A.\".")
	}
	for index, imagePath := range images {
		url, err := uploadFigure(imagePath)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("Gambar soal %d gagal diupload: %v", index+1, err))
			continue
		}
		questions[index].ImageURL = url
	}
	if result.OCRPages > 0 {
		result.Warnings = append(result.Warnings, fmt.Sprintf("%d halaman dibaca dengan OCR (hasil scan/foto), periksa ejaan dan simbol sebelum menyimpan.", result.OCRPages))
	}
	result.Questions = questions
	return result, nil
}

func saveUpload(header *multipart.FileHeader, workDir string, index int) (string, error) {
	source, err := header.Open()
	if err != nil {
		return "", err
	}
	defer source.Close()
	path := filepath.Join(workDir, fmt.Sprintf("upload-%d%s", index, strings.ToLower(filepath.Ext(header.Filename))))
	target, err := os.Create(path)
	if err != nil {
		return "", err
	}
	_, copyErr := io.Copy(target, source)
	closeErr := target.Close()
	if copyErr != nil || closeErr != nil {
		return "", errors.New("gagal menyimpan file import")
	}
	return path, nil
}

type bytesFile struct{ *bytes.Reader }

func (bytesFile) Close() error { return nil }

func uploadFigure(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return stores.UploadToMinio(bytesFile{bytes.NewReader(content)}, os.Getenv("MINIO_PRODUCT_BUCKET"), "quiz-questions", "figure.png", "image/png", int64(len(content)))
}

func runTool(parent context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, toolTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	command := exec.CommandContext(ctx, name, args...)
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", fmt.Errorf("%s belum terpasang di server", name)
		}
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return "", errors.New(message)
	}
	return stdout.String(), nil
}
