package service

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"math"
)

const (
	captchaImgWidth  = 140
	captchaImgHeight = 42
	captchaGIFFrames = 8
)

const (
	palBg0 uint8 = iota
	palBgMid
	palBg1
	palGrid
	palNoiseSoft
	palMaskFill
	palMaskEdge
	palInkStart // 4 组墨水色 × 4 级抗锯齿混合梯度 = 16 色 (7..22)
)

type glyphStroke [][2]float64

type captchaChallengeSpec struct {
	actualType string
	answer     string
	glyphs     []captchaGlyphInstance
	curves     []captchaBezierNoise
	dots       []captchaDotNoise
}

type captchaGlyphInstance struct {
	ch       rune
	rot      float64 // [-1, 1] 归一化随机旋转因子
	dy       float64 // [-1, 1] 归一化随机纵向偏移因子
	phase    float64
	hollow   bool
	hueIndex int
}

type captchaBezierNoise struct {
	y1, cy1, cy2, y2 float64
	hueIndex         int
	dashed           bool
}

type captchaDotNoise struct {
	x, y       float64
	r          float64
	hueIndex   int
	blinkGroup int
}

type captchaNoiseProfile struct {
	curves      int
	dots        int
	maxRotRad   float64
	dyAmp       float64
	waveAmp     float64
	allowHollow bool
	gridCrack   bool
	maskWidth   float64
}

var captchaGlyphMap map[rune][]glyphStroke

func init() {
	captchaGlyphMap = buildCaptchaGlyphMap()
}

// arcPoints 按屏幕顺时针角度系（0°=右, 90°=下, 180°=左, 270°=上）生成平滑椭圆弧顶点序列。
func arcPoints(cx, cy, rx, ry, startDeg, endDeg float64, steps int) [][2]float64 {
	if steps < 2 {
		steps = 2
	}
	pts := make([][2]float64, steps+1)
	for i := 0; i <= steps; i++ {
		deg := startDeg + (endDeg-startDeg)*float64(i)/float64(steps)
		rad := deg * math.Pi / 180.0
		pts[i] = [2]float64{
			cx + rx*math.Cos(rad),
			cy + ry*math.Sin(rad),
		}
	}
	return pts
}

func buildCaptchaGlyphMap() map[rune][]glyphStroke {
	m := make(map[rune][]glyphStroke, 40)

	// 数字 0-9（算术模式全量使用，字符模式仅使用 2-9）
	m['0'] = []glyphStroke{arcPoints(0.50, 0.50, 0.38, 0.44, 0, 360, 16)}
	m['1'] = []glyphStroke{
		{{0.24, 0.22}, {0.52, 0.06}, {0.52, 0.94}},
		{{0.24, 0.94}, {0.80, 0.94}},
	}
	stroke2 := append(arcPoints(0.50, 0.28, 0.36, 0.22, 195, 395, 10), [2]float64{0.14, 0.94}, [2]float64{0.88, 0.94})
	m['2'] = []glyphStroke{stroke2}
	m['3'] = []glyphStroke{
		arcPoints(0.48, 0.27, 0.35, 0.21, 200, 450, 10),
		{{0.36, 0.48}, {0.50, 0.48}},
		arcPoints(0.48, 0.72, 0.38, 0.22, 270, 520, 10),
	}
	m['4'] = []glyphStroke{{{0.68, 0.94}, {0.68, 0.06}, {0.12, 0.68}, {0.90, 0.68}}}
	m['5'] = []glyphStroke{
		{{0.84, 0.06}, {0.20, 0.06}, {0.18, 0.46}},
		arcPoints(0.48, 0.68, 0.38, 0.26, 225, 515, 12),
	}
	m['6'] = []glyphStroke{
		arcPoints(0.50, 0.68, 0.37, 0.26, 0, 360, 14),
		append([][2]float64{{0.13, 0.68}}, arcPoints(0.52, 0.32, 0.39, 0.26, 180, 330, 8)...),
	}
	m['7'] = []glyphStroke{{{0.14, 0.06}, {0.86, 0.06}, {0.38, 0.94}}}
	m['8'] = []glyphStroke{
		arcPoints(0.50, 0.27, 0.34, 0.21, 0, 360, 14),
		arcPoints(0.50, 0.72, 0.39, 0.22, 0, 360, 14),
	}
	m['9'] = []glyphStroke{
		arcPoints(0.50, 0.32, 0.37, 0.26, 0, 360, 14),
		append([][2]float64{{0.87, 0.32}}, arcPoints(0.48, 0.68, 0.39, 0.26, 0, 150, 8)...),
	}

	// 算术运算符
	m['+'] = []glyphStroke{{{0.18, 0.52}, {0.82, 0.52}}, {{0.50, 0.24}, {0.50, 0.80}}}
	m['-'] = []glyphStroke{{{0.20, 0.52}, {0.80, 0.52}}}
	m['×'] = []glyphStroke{{{0.20, 0.26}, {0.80, 0.78}}, {{0.80, 0.26}, {0.20, 0.78}}}
	m['='] = []glyphStroke{{{0.18, 0.38}, {0.82, 0.38}}, {{0.18, 0.66}, {0.82, 0.66}}}
	qHook := append(arcPoints(0.50, 0.26, 0.34, 0.20, 195, 445, 10), [2]float64{0.50, 0.66})
	m['?'] = []glyphStroke{qHook, {{0.50, 0.88}, {0.50, 0.93}}}

	// 高辨识度大写字母（剔除 I 与 O）
	m['A'] = []glyphStroke{{{0.12, 0.94}, {0.50, 0.06}, {0.88, 0.94}}, {{0.25, 0.64}, {0.75, 0.64}}}
	bTop := append([][2]float64{{0.18, 0.06}}, arcPoints(0.52, 0.27, 0.32, 0.21, 270, 450, 8)...)
	bTop = append(bTop, [2]float64{0.18, 0.48})
	bBot := append([][2]float64{{0.18, 0.48}}, arcPoints(0.54, 0.71, 0.34, 0.23, 270, 450, 8)...)
	bBot = append(bBot, [2]float64{0.18, 0.94})
	m['B'] = []glyphStroke{{{0.18, 0.06}, {0.18, 0.94}}, bTop, bBot}
	m['C'] = []glyphStroke{arcPoints(0.54, 0.50, 0.39, 0.44, 42, 318, 14)}
	dCurve := append([][2]float64{{0.18, 0.06}, {0.48, 0.06}}, arcPoints(0.48, 0.50, 0.38, 0.44, 270, 450, 12)...)
	dCurve = append(dCurve, [2]float64{0.18, 0.94}, [2]float64{0.18, 0.06})
	m['D'] = []glyphStroke{dCurve}
	m['E'] = []glyphStroke{{{0.84, 0.06}, {0.18, 0.06}, {0.18, 0.94}, {0.84, 0.94}}, {{0.18, 0.50}, {0.74, 0.50}}}
	m['F'] = []glyphStroke{{{0.84, 0.06}, {0.18, 0.06}, {0.18, 0.94}}, {{0.18, 0.50}, {0.74, 0.50}}}
	m['G'] = []glyphStroke{
		arcPoints(0.54, 0.50, 0.39, 0.44, 35, 320, 14),
		{{0.52, 0.54}, {0.88, 0.54}, {0.88, 0.80}},
	}
	m['H'] = []glyphStroke{{{0.18, 0.06}, {0.18, 0.94}}, {{0.82, 0.06}, {0.82, 0.94}}, {{0.18, 0.50}, {0.82, 0.50}}}
	m['J'] = []glyphStroke{append([][2]float64{{0.76, 0.06}}, arcPoints(0.45, 0.68, 0.31, 0.26, 0, 165, 9)...)}
	m['K'] = []glyphStroke{{{0.18, 0.06}, {0.18, 0.94}}, {{0.84, 0.06}, {0.22, 0.52}, {0.86, 0.94}}}
	m['L'] = []glyphStroke{{{0.20, 0.06}, {0.20, 0.94}, {0.86, 0.94}}}
	m['M'] = []glyphStroke{{{0.12, 0.94}, {0.12, 0.06}, {0.50, 0.62}, {0.88, 0.06}, {0.88, 0.94}}}
	m['N'] = []glyphStroke{{{0.16, 0.94}, {0.16, 0.06}, {0.84, 0.94}, {0.84, 0.06}}}
	pLobe := append([][2]float64{{0.18, 0.94}, {0.18, 0.06}, {0.52, 0.06}}, arcPoints(0.52, 0.30, 0.32, 0.24, 270, 450, 9)...)
	pLobe = append(pLobe, [2]float64{0.18, 0.54})
	m['P'] = []glyphStroke{pLobe}
	m['Q'] = []glyphStroke{arcPoints(0.50, 0.48, 0.38, 0.42, 0, 360, 16), {{0.56, 0.64}, {0.88, 0.95}}}
	m['R'] = []glyphStroke{pLobe, {{0.48, 0.54}, {0.86, 0.94}}}
	sCurve := append(arcPoints(0.50, 0.27, 0.35, 0.21, 335, 95, 10), arcPoints(0.50, 0.72, 0.36, 0.22, 265, 515, 10)...)
	m['S'] = []glyphStroke{sCurve}
	m['T'] = []glyphStroke{{{0.12, 0.06}, {0.88, 0.06}}, {{0.50, 0.06}, {0.50, 0.94}}}
	uCurve := append([][2]float64{{0.16, 0.06}}, arcPoints(0.50, 0.66, 0.34, 0.28, 180, 0, 10)...)
	uCurve = append(uCurve, [2]float64{0.84, 0.06})
	m['U'] = []glyphStroke{uCurve}
	m['V'] = []glyphStroke{{{0.14, 0.06}, {0.50, 0.94}, {0.86, 0.06}}}
	m['W'] = []glyphStroke{{{0.08, 0.06}, {0.28, 0.94}, {0.50, 0.36}, {0.72, 0.94}, {0.92, 0.06}}}
	m['X'] = []glyphStroke{{{0.16, 0.06}, {0.84, 0.94}}, {{0.84, 0.06}, {0.16, 0.94}}}
	m['Y'] = []glyphStroke{{{0.14, 0.06}, {0.50, 0.52}, {0.86, 0.06}}, {{0.50, 0.52}, {0.50, 0.94}}}
	m['Z'] = []glyphStroke{{{0.16, 0.06}, {0.84, 0.06}, {0.16, 0.94}, {0.84, 0.94}}}

	return m
}

func blendRGBA(bg, fg color.RGBA, alpha float64) color.RGBA {
	inv := 1.0 - alpha
	return color.RGBA{
		R: uint8(float64(bg.R)*inv + float64(fg.R)*alpha + 0.5),
		G: uint8(float64(bg.G)*inv + float64(fg.G)*alpha + 0.5),
		B: uint8(float64(bg.B)*inv + float64(fg.B)*alpha + 0.5),
		A: 255,
	}
}

func buildCaptchaPalette(dark bool) color.Palette {
	var bg0, bgMid, bg1, gridCol, noiseCol, maskFill, maskEdge color.RGBA
	var inks [4]color.RGBA

	if dark {
		bg0 = color.RGBA{20, 28, 26, 255}
		bgMid = color.RGBA{24, 34, 31, 255}
		bg1 = color.RGBA{29, 41, 38, 255}
		gridCol = color.RGBA{34, 54, 49, 255}
		noiseCol = color.RGBA{72, 92, 88, 255}
		maskFill = color.RGBA{18, 26, 24, 255}
		maskEdge = color.RGBA{45, 212, 191, 255}
		inks = [4]color.RGBA{
			{94, 234, 212, 255},  // 青碧
			{251, 191, 36, 255},  // 琥珀金
			{147, 197, 253, 255}, // 晴空蓝
			{253, 164, 175, 255}, // 珊瑚粉
		}
	} else {
		bg0 = color.RGBA{248, 247, 242, 255}
		bgMid = color.RGBA{243, 241, 234, 255}
		bg1 = color.RGBA{236, 233, 224, 255}
		gridCol = color.RGBA{223, 228, 224, 255}
		noiseCol = color.RGBA{168, 176, 182, 255}
		maskFill = color.RGBA{244, 242, 235, 255}
		maskEdge = color.RGBA{15, 118, 110, 255}
		inks = [4]color.RGBA{
			{15, 118, 110, 255}, // 温润青瓷
			{30, 58, 138, 255},  // 靛青
			{154, 52, 18, 255},  // 赭石暖棕
			{55, 65, 81, 255},   // 墨灰
		}
	}

	pal := make(color.Palette, 0, 24)
	pal = append(pal, bg0, bgMid, bg1, gridCol, noiseCol, maskFill, maskEdge)
	steps := [4]float64{0.28, 0.54, 0.80, 1.0}
	for _, ink := range inks {
		for _, a := range steps {
			pal = append(pal, blendRGBA(bgMid, ink, a))
		}
	}
	return pal
}

func resolveNoiseProfile(level int) captchaNoiseProfile {
	switch level {
	case 1:
		return captchaNoiseProfile{curves: 1, dots: 8, maxRotRad: 0.08, dyAmp: 1.5, waveAmp: 1.4, allowHollow: false, gridCrack: false, maskWidth: 22}
	case 2:
		return captchaNoiseProfile{curves: 2, dots: 18, maxRotRad: 0.19, dyAmp: 3.2, waveAmp: 2.6, allowHollow: false, gridCrack: false, maskWidth: 28}
	case 3:
		return captchaNoiseProfile{curves: 4, dots: 34, maxRotRad: 0.30, dyAmp: 4.5, waveAmp: 3.8, allowHollow: true, gridCrack: true, maskWidth: 34}
	default:
		return captchaNoiseProfile{curves: 6, dots: 54, maxRotRad: 0.40, dyAmp: 5.8, waveAmp: 5.2, allowHollow: true, gridCrack: true, maskWidth: 40}
	}
}

func inkColorIndex(hueIndex, step int) uint8 {
	if step < 0 {
		step = 0
	} else if step > 3 {
		step = 3
	}
	return palInkStart + uint8((hueIndex%4)*4+step)
}

func putAntiAliasedInk(img *image.Paletted, x, y, hue int, coverage float64) {
	if x < 0 || x >= captchaImgWidth || y < 0 || y >= captchaImgHeight || coverage <= 0.05 {
		return
	}
	if coverage > 1 {
		coverage = 1
	}
	step := int(coverage * 3.99)
	target := inkColorIndex(hue, step)
	offset := img.PixOffset(x, y)
	cur := img.Pix[offset]
	if cur < palInkStart || step >= 2 || (cur/4 == target/4 && target > cur) {
		img.Pix[offset] = target
	}
}

func pointToSegmentDistance(px, py, ax, ay, bx, by float64) float64 {
	vx, vy := bx-ax, by-ay
	wx, wy := px-ax, py-ay
	lenSq := vx*vx + vy*vy
	if lenSq <= 1e-9 {
		return math.Hypot(px-ax, py-ay)
	}
	t := (wx*vx + wy*vy) / lenSq
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	projX, projY := ax+t*vx, ay+t*vy
	return math.Hypot(px-projX, py-projY)
}

// renderSingleCaptchaFrame 绘制指定相位 phase ∈ [0, 1) 与离散帧索引下的单帧调色板图像。
func renderSingleCaptchaFrame(pal color.Palette, spec *captchaChallengeSpec, style string, noiseLv int, phase float64, frameIdx int) *image.Paletted {
	img := image.NewPaletted(image.Rect(0, 0, captchaImgWidth, captchaImgHeight), pal)
	prof := resolveNoiseProfile(noiseLv)
	radPhase := phase * 2 * math.Pi

	// 1. 柔和三段式渐变背景与可选防切割网格裂纹
	for y := 0; y < captchaImgHeight; y++ {
		rowOffset := y * img.Stride
		for x := 0; x < captchaImgWidth; x++ {
			score := x + y*2
			bgIdx := palBgMid
			if score < 70 {
				bgIdx = palBg0
			} else if score > 155 {
				bgIdx = palBg1
			}
			img.Pix[rowOffset+x] = bgIdx
		}
	}

	if prof.gridCrack {
		shift := 0
		if style == CaptchaStyleWaveAnim {
			shift = int(phase * 14)
		}
		for y := 0; y < captchaImgHeight; y++ {
			for x := 0; x < captchaImgWidth; x++ {
				if (x+y/2+shift)%14 == 0 {
					img.Pix[img.PixOffset(x, y)] = palGrid
				}
			}
		}
	}

	// 2. 底层噪斑圆点（时序闪现模式下奇偶帧动态跳变）
	for i := 0; i < prof.dots && i < len(spec.dots); i++ {
		d := spec.dots[i]
		if style == CaptchaStyleBlinkAnim && (frameIdx+d.blinkGroup)%2 == 0 {
			continue
		}
		dy := 0.0
		if style == CaptchaStyleWaveAnim {
			dy = math.Sin(radPhase+d.x*0.08) * 1.6
		}
		cx, cy := d.x, d.y+dy
		minX, maxX := int(cx-d.r-1), int(cx+d.r+1)
		minY, maxY := int(cy-d.r-1), int(cy+d.r+1)
		for py := minY; py <= maxY; py++ {
			if py < 0 || py >= captchaImgHeight {
				continue
			}
			for px := minX; px <= maxX; px++ {
				if px < 0 || px >= captchaImgWidth {
					continue
				}
				dist := math.Hypot(float64(px)-cx, float64(py)-cy)
				if dist <= d.r {
					if noiseLv >= 3 {
						putAntiAliasedInk(img, px, py, d.hueIndex, 0.45)
					} else {
						img.Pix[img.PixOffset(px, py)] = palNoiseSoft
					}
				}
			}
		}
	}

	// 3. 矢量化抗锯齿字符 SDF 光栅化（支持旋转、正弦波畸变、闭合空心字与时序拆帧）
	count := len(spec.glyphs)
	padX := 25.0
	glyphW, glyphH := 14.5, 22.0
	outerR := 1.60
	if count == 5 {
		padX = 20.0
		glyphW, glyphH = 13.5, 21.0
		outerR = 1.52
	} else if count >= 6 {
		padX = 14.0
		glyphW, glyphH = 11.2, 18.8
		outerR = 1.42
	}
	stepX := 0.0
	if count > 1 {
		stepX = (float64(captchaImgWidth) - padX*2) / float64(count-1)
	}

	for i, g := range spec.glyphs {
		strokes := captchaGlyphMap[g.ch]
		if len(strokes) == 0 {
			continue
		}

		// 时序闪现模式：任意单帧隐去 1~2 个字符（仅留极浅底影），单帧静态截图永远缺字，连续动画肉眼清晰可读
		alphaScale := 1.0
		if style == CaptchaStyleBlinkAnim {
			slotA := frameIdx % count
			slotB := (frameIdx + (count+1)/2) % count
			if i == slotA || (noiseLv >= 3 && i == slotB) {
				alphaScale = 0.08
			}
		}

		gx := padX + float64(i)*stepX
		if count == 1 {
			gx = float64(captchaImgWidth) / 2
		}
		gy := float64(captchaImgHeight)/2 + g.dy*prof.dyAmp
		rot := g.rot * prof.maxRotRad

		if style == CaptchaStyleWaveAnim {
			gy += math.Sin(radPhase+float64(i)*0.95) * prof.waveAmp
			rot += math.Cos(radPhase+g.phase) * 0.11
		} else if style == CaptchaStyleScanAnim {
			gy += math.Sin(radPhase+float64(i)*1.1) * (prof.waveAmp * 0.45)
		}

		cosR, sinR := math.Cos(rot), math.Sin(rot)
		scaledStrokes := make([]glyphStroke, len(strokes))
		for si, st := range strokes {
			pts := make([][2]float64, len(st))
			for pi, p := range st {
				pts[pi] = [2]float64{(p[0] - 0.5) * glyphW, (p[1] - 0.5) * glyphH}
			}
			scaledStrokes[si] = pts
		}

		boxX := int(math.Ceil(glyphW*0.75 + 4))
		boxY := int(math.Ceil(glyphH*0.72 + 4))
		minX, maxX := int(gx)-boxX, int(gx)+boxX
		minY, maxY := int(gy)-boxY, int(gy)+boxY

		useHollow := prof.allowHollow && g.hollow
		for py := minY; py <= maxY; py++ {
			if py < 0 || py >= captchaImgHeight {
				continue
			}
			for px := minX; px <= maxX; px++ {
				if px < 0 || px >= captchaImgWidth {
					continue
				}
				dx := float64(px) - gx
				dy := float64(py) - gy
				if style == CaptchaStyleWaveAnim && noiseLv >= 3 {
					dy += math.Sin(radPhase*2+float64(px)*0.16) * 1.1
				}
				lx := dx*cosR + dy*sinR
				ly := -dx*sinR + dy*cosR

				minD := 999.0
				for _, st := range scaledStrokes {
					for k := 0; k+1 < len(st); k++ {
						d := pointToSegmentDistance(lx, ly, st[k][0], st[k][1], st[k+1][0], st[k+1][1])
						if d < minD {
							minD = d
						}
					}
				}

				var cov float64
				if useHollow {
					cov = 0.52 + 0.48 - math.Abs(minD-1.35)
				} else {
					cov = outerR + 0.55 - minD
				}
				if cov > 0 {
					if cov > 1 {
						cov = 1
					}
					putAntiAliasedInk(img, px, py, g.hueIndex, cov*alphaScale)
				}
			}
		}
	}

	// 4. 顶层贝塞尔混淆曲线
	for i := 0; i < prof.curves && i < len(spec.curves); i++ {
		c := spec.curves[i]
		waveOff := 0.0
		if style != CaptchaStyleStatic {
			waveOff = math.Sin(radPhase+float64(i)*1.3) * 4.2
		}
		p0x, p0y := 5.0, c.y1+waveOff*0.4
		p1x, p1y := float64(captchaImgWidth)*0.33, c.cy1-waveOff
		p2x, p2y := float64(captchaImgWidth)*0.66, c.cy2+waveOff
		p3x, p3y := float64(captchaImgWidth)-5.0, c.y2-waveOff*0.4

		const segs = 36
		prevX, prevY := p0x, p0y
		for s := 1; s <= segs; s++ {
			t := float64(s) / float64(segs)
			u := 1 - t
			nx := u*u*u*p0x + 3*u*u*t*p1x + 3*u*t*t*p2x + t*t*t*p3x
			ny := u*u*u*p0y + 3*u*u*t*p1y + 3*u*t*t*p2y + t*t*t*p3y
			if !c.dashed || s%2 == 0 {
				drawCaptchaSegment(img, prevX, prevY, nx, ny, c.hueIndex, noiseLv >= 3)
			}
			prevX, prevY = nx, ny
		}
	}

	// 5. 游走斜向光栅遮罩（scan_anim 专属，单帧局部遮挡防静态截屏）
	if style == CaptchaStyleScanAnim {
		pingPong := phase * 2
		if pingPong > 1 {
			pingPong = 2 - pingPong
		}
		bandCenter := 16.0 + pingPong*float64(captchaImgWidth-32)
		halfW := prof.maskWidth / 2.0
		for y := 0; y < captchaImgHeight; y++ {
			slant := -float64(y) * 0.24
			left := bandCenter - halfW + slant
			right := bandCenter + halfW + slant
			for x := int(left - 1); x <= int(right+1); x++ {
				if x < 0 || x >= captchaImgWidth {
					continue
				}
				fx := float64(x)
				if fx >= left && fx <= right {
					if fx-left < 1.3 || right-fx < 1.3 {
						img.Pix[img.PixOffset(x, y)] = palMaskEdge
					} else {
						img.Pix[img.PixOffset(x, y)] = palMaskFill
					}
				}
			}
		}
	}

	return img
}

func drawCaptchaSegment(img *image.Paletted, ax, ay, bx, by float64, hue int, colored bool) {
	minX := int(math.Min(ax, bx) - 2)
	maxX := int(math.Max(ax, bx) + 2)
	minY := int(math.Min(ay, by) - 2)
	maxY := int(math.Max(ay, by) + 2)
	for py := minY; py <= maxY; py++ {
		if py < 0 || py >= captchaImgHeight {
			continue
		}
		for px := minX; px <= maxX; px++ {
			if px < 0 || px >= captchaImgWidth {
				continue
			}
			d := pointToSegmentDistance(float64(px), float64(py), ax, ay, bx, by)
			if d <= 0.95 {
				if colored {
					putAntiAliasedInk(img, px, py, hue, 0.72*(1.15-d))
				} else {
					img.Pix[img.PixOffset(px, py)] = palNoiseSoft
				}
			}
		}
	}
}

// encodeCaptchaDataURI 按指定样式将验证码题目编码为静态 PNG 或多帧循环 GIF 的 Base64 Data URI。
func encodeCaptchaDataURI(spec *captchaChallengeSpec, style string, noiseLv int, dark bool, speed float64, freezeSingleFrame bool) (string, error) {
	pal := buildCaptchaPalette(dark)
	noiseLv = normalizeCaptchaNoiseLevel(noiseLv)
	speed = normalizeCaptchaSpeed(speed)

	if style == CaptchaStyleStatic || freezeSingleFrame {
		frozenPhase := 0.0
		frozenIdx := 0
		if freezeSingleFrame && style != CaptchaStyleStatic {
			frozenPhase = 0.28
			frozenIdx = 2
		}
		frame := renderSingleCaptchaFrame(pal, spec, style, noiseLv, frozenPhase, frozenIdx)
		var buf bytes.Buffer
		if err := png.Encode(&buf, frame); err != nil {
			return "", err
		}
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
	}

	delayCs := int(math.Round(11.0 / speed))
	if delayCs < 5 {
		delayCs = 5
	} else if delayCs > 24 {
		delayCs = 24
	}

	anim := &gif.GIF{
		Image:     make([]*image.Paletted, captchaGIFFrames),
		Delay:     make([]int, captchaGIFFrames),
		LoopCount: 0,
	}
	for f := 0; f < captchaGIFFrames; f++ {
		phase := float64(f) / float64(captchaGIFFrames)
		anim.Image[f] = renderSingleCaptchaFrame(pal, spec, style, noiseLv, phase, f)
		anim.Delay[f] = delayCs
	}

	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, anim); err != nil {
		return "", err
	}
	return "data:image/gif;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}
