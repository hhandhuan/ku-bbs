package service

import (
	"context"
	"crypto/rand"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/redis/go-redis/v9"
)

// safeCaptchaAlphabet 验证码字符集（剔除 0/O/1/I 等易混淆字符）。
const safeCaptchaAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

type CaptchaChallenge struct {
	ID         string `json:"id"`
	ImageURI   string `json:"image_uri"`
	SVGDataURI string `json:"svg_data_uri"`
	ActualType string `json:"actual_type"`
	Animated   bool   `json:"animated"`
	Required   bool   `json:"required"`
}

type CaptchaPreviewInput struct {
	Type       string
	Style      string
	NoiseLevel int
	Palette    string
	Length     int
	Speed      float64
	Theme      string
	Freeze     bool
}

type CaptchaPreviewBundle struct {
	ActualType string            `json:"actual_type"`
	Answer     string            `json:"answer"`
	Images     map[string]string `json:"images"`
}

type CaptchaService struct {
	rdb     *redis.Client
	siteSvc *SiteService
}

// NewCaptchaService 创建支持多样式动静态 GIF/PNG 与智能风控触发的验证码服务实例。
func NewCaptchaService(rdb *redis.Client, siteSvc *SiteService) *CaptchaService {
	return &CaptchaService{
		rdb:     rdb,
		siteSvc: siteSvc,
	}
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

func cryptoFloatRange(min, max float64) float64 {
	const precision = 10000
	r := float64(cryptoInt(precision+1)) / float64(precision)
	return min + (max-min)*r
}

func (s *CaptchaService) currentConfig(ctx context.Context) SiteConfig {
	if s != nil && s.siteSvc != nil {
		return s.siteSvc.GetConfig(ctx)
	}
	return DefaultSiteConfig("")
}

func resolveCaptchaDarkCanvas(paletteMode, clientTheme string) bool {
	switch normalizeCaptchaPalette(paletteMode) {
	case CaptchaPaletteObsidian:
		return true
	case CaptchaPalettePaper:
		return false
	default:
		return strings.TrimSpace(clientTheme) == "dark"
	}
}

func loginFailIPKey(ip string) string {
	return "kubbs:login_fail:ip:" + strings.TrimSpace(ip)
}

func loginFailAcctKey(account string) string {
	return "kubbs:login_fail:acct:" + strings.ToLower(strings.TrimSpace(account))
}

// NeedsLoginCaptcha 根据当前后台触发策略与近期登录失败计数判断本次登录是否需要校验验证码。
func (s *CaptchaService) NeedsLoginCaptcha(ctx context.Context, ip, account string) bool {
	cfg := s.currentConfig(ctx)
	switch cfg.CaptchaTrigger {
	case CaptchaTriggerRegisterOnly:
		return false
	case CaptchaTriggerAlways:
		return true
	default:
		if s.rdb == nil {
			return true
		}
		if strings.TrimSpace(ip) != "" {
			if cnt, err := s.rdb.Get(ctx, loginFailIPKey(ip)).Int(); err == nil && cnt >= SmartCaptchaFailThreshold {
				return true
			}
		}
		if strings.TrimSpace(account) != "" {
			if cnt, err := s.rdb.Get(ctx, loginFailAcctKey(account)).Int(); err == nil && cnt >= SmartCaptchaFailThreshold {
				return true
			}
		}
		return false
	}
}

// RecordLoginFailure 记录一次密码登录失败，并返回下一次尝试是否需要强制开启验证码。
func (s *CaptchaService) RecordLoginFailure(ctx context.Context, ip, account string) bool {
	if s.rdb != nil {
		pipe := s.rdb.Pipeline()
		if strings.TrimSpace(ip) != "" {
			ipKey := loginFailIPKey(ip)
			pipe.Incr(ctx, ipKey)
			pipe.Expire(ctx, ipKey, LoginRiskWindow)
		}
		if strings.TrimSpace(account) != "" {
			acctKey := loginFailAcctKey(account)
			pipe.Incr(ctx, acctKey)
			pipe.Expire(ctx, acctKey, LoginRiskWindow)
		}
		_, _ = pipe.Exec(ctx)
	}
	return s.NeedsLoginCaptcha(ctx, ip, account)
}

// ClearLoginFailures 在用户成功登录后清理对应的失败风险计数。
func (s *CaptchaService) ClearLoginFailures(ctx context.Context, ip, account string) {
	if s.rdb == nil {
		return
	}
	var keys []string
	if strings.TrimSpace(ip) != "" {
		keys = append(keys, loginFailIPKey(ip))
	}
	if strings.TrimSpace(account) != "" {
		keys = append(keys, loginFailAcctKey(account))
	}
	if len(keys) > 0 {
		_ = s.rdb.Del(ctx, keys...).Err()
	}
}

// Generate 生成默认注册场景下的图形验证码挑战并写入 Redis。
func (s *CaptchaService) Generate(ctx context.Context) (*CaptchaChallenge, error) {
	return s.GenerateForScene(ctx, "register", "light", "", true)
}

// GenerateForScene 按业务场景（login / register）与客户端明暗主题生成验证码挑战。
func (s *CaptchaService) GenerateForScene(ctx context.Context, scene, clientTheme, ip string, force bool) (*CaptchaChallenge, error) {
	if !force && strings.TrimSpace(scene) == "login" && !s.NeedsLoginCaptcha(ctx, ip, "") {
		return &CaptchaChallenge{Required: false}, nil
	}

	cfg := s.currentConfig(ctx)
	spec := buildCaptchaChallengeSpec(cfg.CaptchaType, cfg.CaptchaLength)
	dark := resolveCaptchaDarkCanvas(cfg.CaptchaPalette, clientTheme)

	uri, err := encodeCaptchaDataURI(spec, cfg.CaptchaStyle, cfg.CaptchaNoiseLevel, dark, cfg.CaptchaSpeed, false)
	if err != nil {
		return nil, err
	}

	if s.rdb == nil {
		return nil, fmt.Errorf("captcha redis client is not initialized")
	}
	id := generateToken(16)
	if err := s.rdb.Set(ctx, "kubbs:captcha:"+id, strings.ToUpper(spec.answer), CaptchaTTL).Err(); err != nil {
		return nil, err
	}

	return &CaptchaChallenge{
		ID:         id,
		ImageURI:   uri,
		SVGDataURI: uri,
		ActualType: spec.actualType,
		Animated:   cfg.CaptchaStyle != CaptchaStyleStatic,
		Required:   true,
	}, nil
}

// Verify 校验并单次消费 Redis 中的验证码答案（字母不区分大小写），防止重放与穷举。
func (s *CaptchaService) Verify(ctx context.Context, id, answer string) error {
	id = strings.TrimSpace(id)
	answer = strings.TrimSpace(answer)
	if id == "" || answer == "" {
		return fmt.Errorf("%w: 请先输入验证码完成人机校验", ErrInvalidInput)
	}
	if s.rdb == nil {
		return fmt.Errorf("captcha redis client is not initialized")
	}
	key := "kubbs:captcha:" + id
	expected, err := s.rdb.GetDel(ctx, key).Result()
	if err != nil || expected == "" {
		return fmt.Errorf("%w: 验证码已过期或无效，请点击图片刷新重试", ErrInvalidInput)
	}
	if !strings.EqualFold(answer, expected) {
		return fmt.Errorf("%w: 验证码输入错误，请重新输入", ErrInvalidInput)
	}
	return nil
}

// RenderPreview 无需写入 Redis，直接在内存中按指定参数生成全部 4 种样式的预览图像供后台实时对比。
func (s *CaptchaService) RenderPreview(in CaptchaPreviewInput) (*CaptchaPreviewBundle, error) {
	qType := normalizeCaptchaType(in.Type)
	qLen := normalizeCaptchaLength(in.Length)
	noiseLv := normalizeCaptchaNoiseLevel(in.NoiseLevel)
	speed := normalizeCaptchaSpeed(in.Speed)
	dark := resolveCaptchaDarkCanvas(in.Palette, in.Theme)

	spec := buildCaptchaChallengeSpec(qType, qLen)
	styles := []string{
		CaptchaStyleStatic,
		CaptchaStyleScanAnim,
		CaptchaStyleBlinkAnim,
		CaptchaStyleWaveAnim,
	}
	images := make(map[string]string, len(styles))
	for _, st := range styles {
		uri, err := encodeCaptchaDataURI(spec, st, noiseLv, dark, speed, in.Freeze)
		if err != nil {
			return nil, err
		}
		images[st] = uri
	}

	return &CaptchaPreviewBundle{
		ActualType: spec.actualType,
		Answer:     spec.answer,
		Images:     images,
	}, nil
}

func buildCaptchaChallengeSpec(typeMode string, charLen int) *captchaChallengeSpec {
	actualType := normalizeCaptchaType(typeMode)
	if actualType == CaptchaTypeMixed {
		if cryptoInt(2) == 0 {
			actualType = CaptchaTypeMath
		} else {
			actualType = CaptchaTypeAlphanum
		}
	}

	var display string
	var answer string
	if actualType == CaptchaTypeMath {
		expr, ans := generateArithmeticExpr()
		display = expr
		answer = strconv.Itoa(ans)
	} else {
		codeLen := normalizeCaptchaLength(charLen)
		var b strings.Builder
		alphaRunes := []rune(safeCaptchaAlphabet)
		for i := 0; i < codeLen; i++ {
			b.WriteRune(alphaRunes[cryptoInt(len(alphaRunes))])
		}
		display = b.String()
		answer = display
	}

	runes := []rune(display)
	glyphs := make([]captchaGlyphInstance, len(runes))
	for i, r := range runes {
		glyphs[i] = captchaGlyphInstance{
			ch:       r,
			rot:      cryptoFloatRange(-1, 1),
			dy:       cryptoFloatRange(-1, 1),
			phase:    cryptoFloatRange(0, math.Pi*2),
			hollow:   cryptoInt(100) < 38,
			hueIndex: (i + cryptoInt(2)) % 4,
		}
	}

	curves := make([]captchaBezierNoise, 6)
	for i := range curves {
		curves[i] = captchaBezierNoise{
			y1:       cryptoFloatRange(6, captchaImgHeight-6),
			cy1:      cryptoFloatRange(2, captchaImgHeight-2),
			cy2:      cryptoFloatRange(2, captchaImgHeight-2),
			y2:       cryptoFloatRange(6, captchaImgHeight-6),
			hueIndex: cryptoInt(4),
			dashed:   cryptoInt(100) < 45,
		}
	}

	dots := make([]captchaDotNoise, 60)
	for i := range dots {
		dots[i] = captchaDotNoise{
			x:          cryptoFloatRange(4, captchaImgWidth-4),
			y:          cryptoFloatRange(4, captchaImgHeight-4),
			r:          cryptoFloatRange(0.9, 1.9),
			hueIndex:   cryptoInt(4),
			blinkGroup: cryptoInt(2),
		}
	}

	return &captchaChallengeSpec{
		actualType: actualType,
		answer:     answer,
		glyphs:     glyphs,
		curves:     curves,
		dots:       dots,
	}
}

// generateArithmeticExpr 随机生成紧凑型加、减或表内乘法算式（不含空格以适配固定画布宽度）。
func generateArithmeticExpr() (string, int) {
	op := cryptoInt(3)
	switch op {
	case 0:
		a := 6 + cryptoInt(20)
		b := 2 + cryptoInt(15)
		return fmt.Sprintf("%d+%d=?", a, b), a + b
	case 1:
		a := 12 + cryptoInt(20)
		b := 2 + cryptoInt(a-2)
		return fmt.Sprintf("%d-%d=?", a, b), a - b
	default:
		a := 2 + cryptoInt(8)
		b := 2 + cryptoInt(8)
		return fmt.Sprintf("%d×%d=?", a, b), a * b
	}
}
