package game

import "unicode/utf8"

// The names the EN client accepts: nameValidityCheck(name,
// min, max) [cliente: support/helpers/m02.lua nameValidityCheck], with
// PLATFORM_CODE == PLATFORM_US (main.lua):
//   - checkSpaceValid is always true on US;
//   - filterEgyUnicode(filterSpecChars(name)) has to give the name back:
//     every character has to be one filterSpecChars keeps (nameKeptUS);
//   - the length counted by utf8_to_unicode (support/helpers/luasupport.lua):
//     1 per character below U+0100, 2 for the rest, between min and max.
//
// wordVer (the banned words, playerinfo_mask_word) isn't mirrored: the client
// refuses them before sending.
func nameValidityCheck(name string, minWidth, maxWidth int) bool {
	if !utf8.ValidString(name) || nameKeptUS(name) != name {
		return false
	}
	width := nameWidth(name)
	return width >= minWidth && width <= maxWidth
}

// nameWidth is utf8_to_unicode's count: a character whose code point fits
// in one byte counts 1, any other 2.
func nameWidth(name string) int {
	width := 0
	for _, r := range name {
		if r < 0x100 {
			width++
		} else {
			width += 2
		}
	}
	return width
}

// nameKeptUS is filterSpecChars on PLATFORM_US: the bytes it keeps, in
// order. Kept: ASCII letters, digits and "_", "-", "(", ")"; the 3-byte
// characters led by 0xE4-0xE9 (CJK); "·" (C2 B7); the fullwidth parens
// (EF BC 88/89); Greek α..ω (CE B1-BF, CF 80-86); on US also a space that
// isn't the first byte nor followed by another space, and the Latin-1
// letters (C3 xx). The JP (E3) and KR (E0+) branches don't apply on US.
// filterEgyUnicode drops Egyptian hieroglyphs, which this already
// drops (4-byte characters aren't kept).
func nameKeptUS(name string) string {
	b := []byte(name)
	out := make([]byte, 0, len(b))
	at := func(i int) (byte, bool) {
		if i < len(b) {
			return b[i], true
		}
		return 0, false
	}
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c >= '0' && c <= '9', c >= 'A' && c <= 'Z', c == '_', c >= 'a' && c <= 'z':
			out = append(out, c)
		case c >= 228 && c <= 233:
			n1, ok1 := at(i + 1)
			n2, ok2 := at(i + 2)
			if ok1 && ok2 && n1 >= 128 && n1 <= 191 && n2 >= 128 && n2 <= 191 {
				out = append(out, c, n1, n2)
				i += 2
			}
		case c == '-', c == '(', c == ')':
			out = append(out, c)
		case c == 194:
			if n, ok := at(i + 1); ok && n == 183 {
				out = append(out, c, n)
				i++
			}
		case c == 239:
			n1, _ := at(i + 1)
			n2, _ := at(i + 2)
			if n1 == 188 && (n2 == 136 || n2 == 137) {
				out = append(out, c, n1, n2)
				i += 2
			}
		case c == 206 || c == 207:
			if n, ok := at(i + 1); ok && (c == 206 && n >= 177 || c == 207 && n <= 134) {
				out = append(out, c, n)
				i++
			}
		default: // PLATFORM_US
			if n, _ := at(i + 1); i != 0 && c == ' ' && n != ' ' {
				out = append(out, c)
			}
			if c >= 192 && c <= 223 {
				n, ok := at(i + 1)
				i++
				if c == 195 && ok && n <= 191 { // (194 never gets here)
					out = append(out, c, n)
				}
			}
		}
	}
	return string(out)
}
