package handler

import (
	"testing"
)

func TestDetectImageExtSecurity(t *testing.T) {
	pngHeader := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, make([]byte, 32)...)
	ext, err := detectImageExt(pngHeader, "photo.png", ImageUploadSpec{})
	if err != nil || ext != ".png" {
		t.Fatalf("expected .png for valid PNG header, got ext=%q err=%v", ext, err)
	}

	cleanSVG := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10"/></svg>`)
	if _, err := detectImageExt(cleanSVG, "icon.svg", ImageUploadSpec{AllowSVG: false, TypeErrMsg: "不支持 SVG"}); err == nil {
		t.Fatal("expected SVG to be rejected when AllowSVG is false")
	}
	if ext, err := detectImageExt(cleanSVG, "icon.svg", ImageUploadSpec{AllowSVG: true}); err != nil || ext != ".svg" {
		t.Fatalf("expected clean SVG to pass when AllowSVG is true, got ext=%q err=%v", ext, err)
	}
	upperSVG := []byte(`<SVG xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><RECT width="24" height="24"/></SVG>`)
	if ext, err := detectImageExt(upperSVG, "upper.svg", ImageUploadSpec{AllowSVG: true}); err != nil || ext != ".svg" {
		t.Fatalf("expected uppercase clean SVG to pass, got ext=%q err=%v", ext, err)
	}

	maliciousSVGs := []struct {
		name string
		body string
	}{
		{"script_tag", `<svg><script>alert(1)</script></svg>`},
		{"event_handler", `<svg onload="alert(1)"><rect width="10" height="10"/></svg>`},
		{"foreign_object", `<svg><foreignObject><iframe src="https://evil.example"></iframe></foreignObject></svg>`},
		{"javascript_uri", `<svg><a href="javascript:alert(1)"><text>x</text></a></svg>`},
		{"entity_obfuscation", `<svg><a href="&#x6a;avascript:alert(1)"><text>x</text></a></svg>`},
		{"smil_animate", `<svg><animate attributeName="href" values="javascript:alert(1)"/></svg>`},
		{"use_external", `<svg><use href="https://evil.example/x.svg#a"/></svg>`},
		{"style_element", `<svg><style>@import url("https://evil.example/x.css");</style></svg>`},
		{"doctype_entity", `<!DOCTYPE svg [<!ENTITY xxe "bad">]><svg><text>&xxe;</text></svg>`},
	}
	for _, tc := range maliciousSVGs {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := detectImageExt([]byte(tc.body), "bad.svg", ImageUploadSpec{AllowSVG: true}); err == nil {
				t.Fatalf("expected malicious SVG (%s) to be rejected", tc.name)
			}
		})
	}
}
