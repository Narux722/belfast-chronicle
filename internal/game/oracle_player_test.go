package game

// Login and player oracles.

import "testing"

// TestOracle_Player_Name: what the EN game accepts as a name
// (support/helpers/m02.lua nameValidityCheck, with the limits
// ChangePlayerNameCommand gives it: 4 to 14):
//
//   - checkSpaceValid returns true with PLATFORM_CODE == PLATFORM_US, which
//     is the EN client's (main.lua): spaces are valid;
//
//   - fewer than 4 characters, "login_newPlayerScene_name_tooShort";
//
//   - more than 14, "login_newPlayerScene_name_tooLong".
//
//   - filterSpecChars on PLATFORM_US: only letters, digits, "_", "-", "(",
//     ")", CJK, "·", wide parentheses, Greek, Latin-1 letters (C3 xx) and a
//     space that is not the first nor followed by another;
//
//   - utf8_to_unicode's length (support/helpers/luasupport.lua): 1 per
//     character below U+0100, 2 for the rest.
//
// Before, the engine refused spaces and did not ask for the minimum
// (validName); the game sent the name and the server refused it with a
// generic error (namecheck.go).
func TestOracle_Player_Name(t *testing.T) {
	cases := []struct {
		name   string
		valido bool
	}{
		{"Javelin", true},
		{"Lt Javelin", true},       // a space: valid in EN
		{"abcd", true},             // 4, the minimum
		{"abc", false},             // 3
		{"abcdefghijklmn", true},   // 14
		{"abcdefghijklmno", false}, // 15
		{"Lt  Javelin", false},     // two spaces in a row: the first is filtered
		{" Javelin", false},        // a space at the start
		{"Javelin ", true},         // at the end it is kept
		{"Lt. Javelin", false},     // the period is not in filterSpecChars
		{"Zoë", false},             // width 3 (ë is U+00EB: 1)
		{"Zoëy", true},             // width 4
		{"中文", true},               // width 4: each CJK counts 2
		{"中文中文中文中", true},          // 14
		{"中文中文中文中文", false},        // 16
		{"Kai-(Mk)_2", true},       // - ( ) _
		{"Javelin!", false},        // signo
		{"Fa	cundo", false},        // a tab
	}
	for _, c := range cases {
		if got := validName(c.name); got != c.valido {
			t.Errorf("%q: the engine says %v, the EN client %v", c.name, got, c.valido)
		}
	}
}
