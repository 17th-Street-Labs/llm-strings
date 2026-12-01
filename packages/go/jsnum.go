package llmstrings

import (
	"math"
	"strconv"
	"strings"
)

func isJSSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', ' ', ' ', ' ', ' ', ' ', ' ', '　', '\ufeff':
		return true
	}
	return r >= ' ' && r <= ' '
}

func jsTrim(s string) string { return strings.TrimFunc(s, isJSSpace) }

// toNumber mirrors JavaScript's Number(string); it returns NaN for non-numeric input.
func toNumber(s string) float64 {
	t := jsTrim(s)
	if t == "" {
		return 0
	}
	if len(t) > 1 && t[0] == '0' {
		base := 0
		switch t[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 0 {
			digits := t[2:]
			if digits == "" {
				return math.NaN()
			}
			v := 0.0
			for _, c := range digits {
				d := -1
				switch {
				case c >= '0' && c <= '9':
					d = int(c - '0')
				case c >= 'a' && c <= 'f':
					d = int(c-'a') + 10
				case c >= 'A' && c <= 'F':
					d = int(c-'A') + 10
				}
				if d < 0 || d >= base {
					return math.NaN()
				}
				v = v*float64(base) + float64(d)
			}
			return v
		}
	}
	sign, body := 1.0, t
	if t[0] == '+' {
		body = t[1:]
	} else if t[0] == '-' {
		sign, body = -1, t[1:]
	}
	if body == "Infinity" {
		return sign * math.Inf(1)
	}
	i, digits := 0, 0
	for i < len(body) && body[i] >= '0' && body[i] <= '9' {
		i++
		digits++
	}
	if i < len(body) && body[i] == '.' {
		i++
		for i < len(body) && body[i] >= '0' && body[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return math.NaN()
	}
	if i < len(body) && (body[i] == 'e' || body[i] == 'E') {
		i++
		if i < len(body) && (body[i] == '+' || body[i] == '-') {
			i++
		}
		start := i
		for i < len(body) && body[i] >= '0' && body[i] <= '9' {
			i++
		}
		if i == start {
			return math.NaN()
		}
	}
	if i != len(body) {
		return math.NaN()
	}
	v, err := strconv.ParseFloat(body, 64)
	if err != nil && !math.IsInf(v, 0) {
		return math.NaN()
	}
	return sign * v
}

// fmtNumber mirrors JavaScript's String(number).
func fmtNumber(x float64) string {
	switch {
	case math.IsNaN(x):
		return "NaN"
	case x == 0:
		return "0"
	case math.IsInf(x, 1):
		return "Infinity"
	case math.IsInf(x, -1):
		return "-Infinity"
	}
	neg := x < 0
	sci := strconv.FormatFloat(math.Abs(x), 'e', -1, 64)
	mant, exps, _ := strings.Cut(sci, "e")
	digits := strings.Replace(mant, ".", "", 1)
	e, _ := strconv.Atoi(exps)
	k, n := len(digits), e+1
	var body string
	switch {
	case k <= n && n <= 21:
		body = digits + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		body = digits[:n] + "." + digits[n:]
	case -6 < n && n <= 0:
		body = "0." + strings.Repeat("0", -n) + digits
	default:
		ee := n - 1
		sign := "+"
		if ee < 0 {
			sign, ee = "-", -ee
		}
		if k == 1 {
			body = digits + "e" + sign + strconv.Itoa(ee)
		} else {
			body = digits[:1] + "." + digits[1:] + "e" + sign + strconv.Itoa(ee)
		}
	}
	if neg {
		return "-" + body
	}
	return body
}
