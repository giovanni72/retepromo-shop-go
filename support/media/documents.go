package media

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"path"
	"strings"
)

const MaxDocumentBytes = 10 << 20

var ErrFileFormat = errors.New("formato del file non valido")
var ErrFileSize = errors.New("dimensione del file non valida")

func InspectFile(ctx context.Context, name string, reader io.ReadSeeker, size int64) (File, Copies, error) {
	extension := strings.ToLower(path.Ext(name))
	switch extension {
	case ".jpg", ".jpeg", ".png", ".webp":
		if size < 1 || size > MaxBytes {
			return File{}, Copies{}, ErrFileSize
		}
		return InspectImage(ctx, reader, size)
	}
	if size < 1 || size > MaxDocumentBytes {
		return File{}, Copies{}, ErrFileSize
	}
	header, err := io.ReadAll(io.LimitReader(reader, 512))
	if err != nil {
		return File{}, Copies{}, err
	}
	contentType := documentType(extension, header)
	if contentType == "" {
		return File{}, Copies{}, ErrFileFormat
	}
	return File{ByteSize: size, ContentType: contentType}, Copies{}, nil
}

func documentType(extension string, header []byte) string {
	isZip := bytes.HasPrefix(header, []byte("PK\x03\x04")) || bytes.HasPrefix(header, []byte("PK\x05\x06"))
	detected := http.DetectContentType(header)
	switch {
	case extension == ".pdf" && detected == "application/pdf":
		return "application/pdf"
	case extension == ".zip" && isZip:
		return "application/zip"
	case extension == ".docx" && isZip:
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case extension == ".xlsx" && isZip:
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case extension == ".doc" && bytes.HasPrefix(header, []byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1")):
		return "application/msword"
	case extension == ".xls" && bytes.HasPrefix(header, []byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1")):
		return "application/vnd.ms-excel"
	}
	text := strings.HasPrefix(detected, "text/") || strings.HasPrefix(detected, "application/xml")
	if text {
		switch extension {
		case ".txt", ".md", ".log":
			return "text/plain"
		case ".csv":
			return "text/csv"
		case ".tsv":
			return "text/tab-separated-values"
		}
	}
	return ""
}
