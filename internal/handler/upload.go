package handler

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/service"
)

var dangerousSVGRe = regexp.MustCompile(`(?i)<(script|foreignobject|iframe|object|embed|meta|link)\b|javascript:|vbscript:|data:text/html|on[a-z]+\s*=|&#x?[0-9a-f]+;`)

type ImageUploadSpec struct {
	UploadDir     string
	FieldName     string
	MaxBytes      int64
	SubDirs       []string // relative to UploadDir (defaults to web/static/uploads)
	AllowGIF      bool
	AllowSVG      bool
	AllowICO      bool
	MissingErrMsg string
	SizeErrMsg    string
	TypeErrMsg    string
}

type UploadedFile struct {
	URL      string
	FullPath string
}

// SaveUploadedImage 校验并检测上传图片的类型与大小，然后保存到 web/static/uploads 目录下。
func SaveUploadedImage(c *gin.Context, spec ImageUploadSpec) (*UploadedFile, error) {
	field := spec.FieldName
	if field == "" {
		field = "file"
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, spec.MaxBytes+4096)

	fileHeader, err := c.FormFile(field)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", service.ErrInvalidInput, spec.MissingErrMsg)
	}
	if fileHeader.Size > spec.MaxBytes {
		return nil, fmt.Errorf("%w: %s", service.ErrInvalidInput, spec.SizeErrMsg)
	}

	src, err := fileHeader.Open()
	if err != nil {
		return nil, err
	}
	defer src.Close()

	data, err := io.ReadAll(io.LimitReader(src, spec.MaxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > spec.MaxBytes {
		return nil, fmt.Errorf("%w: %s", service.ErrInvalidInput, spec.SizeErrMsg)
	}

	ext, err := detectImageExt(data, fileHeader.Filename, spec)
	if err != nil {
		return nil, err
	}

	baseUploadDir := strings.TrimSpace(spec.UploadDir)
	if baseUploadDir == "" {
		baseUploadDir = filepath.Join("web", "static", "uploads")
	}
	dirParts := append([]string{baseUploadDir}, spec.SubDirs...)
	saveDir := filepath.Join(dirParts...)
	if err := os.MkdirAll(saveDir, 0o755); err != nil {
		return nil, err
	}

	randBytes := make([]byte, 10)
	_, _ = rand.Read(randBytes)
	filename := hex.EncodeToString(randBytes) + ext
	fullPath := filepath.Join(saveDir, filename)
	if err := os.WriteFile(fullPath, data, 0o644); err != nil {
		return nil, err
	}

	urlParts := append([]string{"/static/uploads"}, spec.SubDirs...)
	urlParts = append(urlParts, filename)
	return &UploadedFile{
		URL:      path.Join(urlParts...),
		FullPath: fullPath,
	}, nil
}

// detectImageExt 根据文件头 MIME 类型和扩展名检测并返回安全的图片后缀。
func detectImageExt(data []byte, origFilename string, spec ImageUploadSpec) (string, error) {
	mimeType := http.DetectContentType(data)
	switch mimeType {
	case "image/jpeg":
		return ".jpg", nil
	case "image/png":
		return ".png", nil
	case "image/webp":
		return ".webp", nil
	case "image/gif":
		if spec.AllowGIF {
			return ".gif", nil
		}
	case "image/x-icon", "image/vnd.microsoft.icon":
		if spec.AllowICO {
			return ".ico", nil
		}
	}

	origExt := strings.ToLower(filepath.Ext(origFilename))
	if spec.AllowSVG {
		trimmed := bytes.TrimSpace(data)
		if (origExt == ".svg" || bytes.Contains(trimmed[:min(len(trimmed), 256)], []byte("<svg"))) &&
			bytes.Contains(trimmed, []byte("<svg")) {
			if dangerousSVGRe.Match(trimmed) {
				return "", fmt.Errorf("%w: SVG 文件包含不安全的脚本内容", service.ErrInvalidInput)
			}
			return ".svg", nil
		}
	}
	if spec.AllowICO && origExt == ".ico" && len(data) >= 4 && data[0] == 0x00 && data[1] == 0x00 && data[2] == 0x01 && data[3] == 0x00 {
		return ".ico", nil
	}

	return "", fmt.Errorf("%w: %s", service.ErrInvalidInput, spec.TypeErrMsg)
}
