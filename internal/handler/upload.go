package handler

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/xml"
	"errors"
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

var (
	dangerousSVGAttrValRe = regexp.MustCompile(`(?i)javascript:|vbscript:|data:|expression\s*\(|@import|url\s*\(\s*['"]?\s*(?:https?:|//)`)
	safeSVGFragmentRe     = regexp.MustCompile(`^#[A-Za-z0-9_-]+$`)
	allowedSVGElements    = map[string]bool{
		"svg": true, "g": true, "defs": true, "title": true, "desc": true, "symbol": true,
		"path": true, "circle": true, "ellipse": true, "rect": true, "line": true,
		"polyline": true, "polygon": true, "text": true, "tspan": true,
		"lineargradient": true, "radialgradient": true, "stop": true,
		"clippath": true, "mask": true, "pattern": true, "filter": true,
		"fegaussianblur": true, "feoffset": true, "feblend": true, "fecolormatrix": true,
		"fedropshadow": true, "femerge": true, "femergenode": true, "feflood": true,
		"fecomposite": true, "metadata": true,
	}
)

type ImageUploadSpec struct {
	UploadDir     string
	FieldName     string
	MaxBytes      int64
	SubDirs       []string // 相对于 UploadDir 的子目录（默认位于 web/static/uploads 下）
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
		headLower := bytes.ToLower(trimmed[:min(len(trimmed), 256)])
		if origExt == ".svg" || bytes.Contains(headLower, []byte("<svg")) {
			if err := validateSafeSVG(trimmed); err != nil {
				return "", err
			}
			return ".svg", nil
		}
	}
	if spec.AllowICO && origExt == ".ico" && len(data) >= 4 && data[0] == 0x00 && data[1] == 0x00 && data[2] == 0x01 && data[3] == 0x00 {
		return ".ico", nil
	}

	return "", fmt.Errorf("%w: %s", service.ErrInvalidInput, spec.TypeErrMsg)
}

// validateSafeSVG 使用严格 XML 解析与元素/属性白名单校验 SVG，阻断脚本、动画、外部引用与实体注入。
func validateSafeSVG(data []byte) error {
	if len(data) == 0 {
		return fmt.Errorf("%w: SVG 文件内容为空", service.ErrInvalidInput)
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	dec.Entity = map[string]string{}

	hasRoot := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("%w: SVG 文件格式不合法或包含不安全实体", service.ErrInvalidInput)
		}
		switch t := tok.(type) {
		case xml.Directive:
			return fmt.Errorf("%w: SVG 文件禁止包含 DOCTYPE 或实体声明", service.ErrInvalidInput)
		case xml.ProcInst:
			if !strings.EqualFold(t.Target, "xml") {
				return fmt.Errorf("%w: SVG 文件包含不安全的处理指令", service.ErrInvalidInput)
			}
		case xml.StartElement:
			tag := strings.ToLower(t.Name.Local)
			if !hasRoot {
				if tag != "svg" {
					return fmt.Errorf("%w: SVG 文件根节点必须为 svg", service.ErrInvalidInput)
				}
				hasRoot = true
			}
			if !allowedSVGElements[tag] {
				return fmt.Errorf("%w: SVG 文件包含不允许的元素 <%s>", service.ErrInvalidInput, tag)
			}
			for _, attr := range t.Attr {
				name := strings.ToLower(attr.Name.Local)
				val := strings.TrimSpace(attr.Value)
				if strings.HasPrefix(name, "on") {
					return fmt.Errorf("%w: SVG 文件禁止包含事件处理器属性", service.ErrInvalidInput)
				}
				if name == "href" || name == "src" || name == "action" || name == "formaction" {
					if val != "" && !safeSVGFragmentRe.MatchString(val) {
						return fmt.Errorf("%w: SVG 文件禁止包含外部或脚本链接", service.ErrInvalidInput)
					}
				}
				if dangerousSVGAttrValRe.MatchString(val) {
					return fmt.Errorf("%w: SVG 文件包含不安全的属性值", service.ErrInvalidInput)
				}
			}
		}
	}
	if !hasRoot {
		return fmt.Errorf("%w: 未检测到有效的 SVG 内容", service.ErrInvalidInput)
	}
	return nil
}
