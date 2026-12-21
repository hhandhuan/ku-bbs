package service

import "testing"

func TestIsSafeLocalPath(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"/", true},
		{"/t/123?floor=2#floor-2", true},
		{"/b/tech", true},
		{"", false},
		{"//evil.com", false},
		{`/\evil.com`, false},
		{`/t/1\evil`, false},
		{"https://evil.com", false},
		{"javascript:alert(1)", false},
		{"/t/1\r\nLocation: https://evil.com", false},
	}
	for _, tc := range cases {
		if got := IsSafeLocalPath(tc.in); got != tc.want {
			t.Errorf("IsSafeLocalPath(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
