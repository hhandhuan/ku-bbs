package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const captchaTTL = 5 * time.Minute

type CaptchaChallenge struct {
	ID         string `json:"id"`
	SVGDataURI string `json:"svg_data_uri"`
}

type CaptchaService struct {
	rdb *redis.Client
}

// NewCaptchaService 创建并返回算术验证码服务实例。
func NewCaptchaService(rdb *redis.Client) *CaptchaService {
	return &CaptchaService{rdb: rdb}
}

// cryptoInt 使用加密安全随机数生成器返回 [0, max) 范围内的随机整数。
func cryptoInt(max int) int {
	if max <= 1 {
		return 0
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0
	}
	return int(n.Int64())
}

// Generate 生成算术验证码题目和 SVG 图片，并将答案以 5 分钟 TTL 存入 Redis。
func (s *CaptchaService) Generate(ctx context.Context) (*CaptchaChallenge, error) {
	expr, answer := generateArithmeticExpr()
	id := generateToken(16)
	if err := s.rdb.Set(ctx, "kubbs:captcha:"+id, strconv.Itoa(answer), captchaTTL).Err(); err != nil {
		return nil, err
	}
	svg := renderArithmeticSVG(expr)
	uri := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
	return &CaptchaChallenge{
		ID:         id,
		SVGDataURI: uri,
	}, nil
}

// Verify 校验并立即消费 Redis 中的验证码答案，确保单次有效以防止重放或暴力破解。
func (s *CaptchaService) Verify(ctx context.Context, id, answer string) error {
	id = strings.TrimSpace(id)
	answer = strings.TrimSpace(answer)
	if id == "" || answer == "" {
		return fmt.Errorf("%w: 请输入算术验证码结果", ErrInvalidInput)
	}
	key := "kubbs:captcha:" + id
	expected, err := s.rdb.GetDel(ctx, key).Result()
	if err != nil || expected == "" {
		return fmt.Errorf("%w: 验证码已过期或无效，请点击刷新重试", ErrInvalidInput)
	}
	if answer != expected {
		return fmt.Errorf("%w: 验证码计算错误，请重新输入", ErrInvalidInput)
	}
	return nil
}

// generateArithmeticExpr 随机生成加、减或小乘法算术表达式及对应的正确结果。
func generateArithmeticExpr() (string, int) {
	op := cryptoInt(3)
	switch op {
	case 0: // addition
		a := 6 + cryptoInt(20)
		b := 2 + cryptoInt(15)
		return fmt.Sprintf("%d + %d = ?", a, b), a + b
	case 1: // subtraction (always positive)
		a := 12 + cryptoInt(20)
		b := 2 + cryptoInt(a-2)
		return fmt.Sprintf("%d - %d = ?", a, b), a - b
	default: // small multiplication
		a := 2 + cryptoInt(8)
		b := 2 + cryptoInt(8)
		return fmt.Sprintf("%d × %d = ?", a, b), a * b
	}
}

// renderArithmeticSVG 将算术表达式渲染为带有干扰线、噪点和轻微旋转效果的 SVG 图像。
func renderArithmeticSVG(expr string) string {
	// Light-toned card with clear dark ink & subtle anti-OCR noise lines (legible in both Light & Dark themes)
	line1Y1 := 6 + cryptoInt(26)
	line1Y2 := 6 + cryptoInt(26)
	line2Y1 := 6 + cryptoInt(26)
	line2Y2 := 6 + cryptoInt(26)
	dot1X := 12 + cryptoInt(96)
	dot1Y := 6 + cryptoInt(26)
	dot2X := 12 + cryptoInt(96)
	dot2Y := 6 + cryptoInt(26)
	rot := cryptoInt(7) - 3

	return fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" width="124" height="38" viewBox="0 0 124 38">`+
			`<rect width="124" height="38" rx="6" fill="#f1f5f9"/>`+
			`<line x1="6" y1="%d" x2="118" y2="%d" stroke="#cbd5e1" stroke-width="1.3"/>`+
			`<line x1="8" y1="%d" x2="116" y2="%d" stroke="#94a3b8" stroke-width="1" stroke-dasharray="3,3"/>`+
			`<circle cx="%d" cy="%d" r="2.2" fill="#93c5fd" opacity="0.6"/>`+
			`<circle cx="%d" cy="%d" r="1.8" fill="#fca5a5" opacity="0.6"/>`+
			`<text x="62" y="25" text-anchor="middle" font-family="ui-monospace,SFMono-Regular,Menlo,monospace" font-size="17" font-weight="700" fill="#1e293b" letter-spacing="1" transform="rotate(%d 62 19)">%s</text>`+
			`</svg>`,
		line1Y1, line1Y2, line2Y1, line2Y2, dot1X, dot1Y, dot2X, dot2Y, rot, expr,
	)
}
