package game

// Oráculos de login y jugador.

import "testing"

// TestOraculo_Jugador_Nombre: lo que el juego EN acepta como nombre
// (support/helpers/m02.lua nameValidityCheck, con los límites que le pasa
// ChangePlayerNameCommand: 4 a 14):
//
//   - checkSpaceValid devuelve true con PLATFORM_CODE == PLATFORM_US, que es
//     el del cliente EN (main.lua): los espacios valen;
//
//   - menos de 4 caracteres, "login_newPlayerScene_name_tooShort";
//
//   - más de 14, "login_newPlayerScene_name_tooLong".
//
//   - filterSpecChars en PLATFORM_US: solo letras, dígitos, "_", "-", "(",
//     ")", CJK, "·", paréntesis anchos, griego, letras Latin-1 (C3 xx) y un
//     espacio que no sea el primero ni vaya seguido de otro;
//
//   - el largo de utf8_to_unicode (support/helpers/luasupport.lua): 1 por
//     carácter debajo de U+0100, 2 por el resto.
//
// Antes el motor rechazaba los espacios y no pedía el mínimo
// (validName); el juego mandaba el nombre y el servidor lo rechazaba con un
// error genérico (namecheck.go).
func TestOraculo_Jugador_Nombre(t *testing.T) {
	casos := []struct {
		nombre string
		valido bool
	}{
		{"Facundo", true},
		{"Lt Facundo", true},       // espacio: vale en EN
		{"abcd", true},             // 4, el mínimo
		{"abc", false},             // 3
		{"abcdefghijklmn", true},   // 14
		{"abcdefghijklmno", false}, // 15
		{"Lt  Facundo", false},     // dos espacios seguidos: el primero se filtra
		{" Facundo", false},        // espacio al principio
		{"Facundo ", true},         // al final se conserva
		{"Lt. Facundo", false},     // el punto no está en filterSpecChars
		{"Zoë", false},             // ancho 3 (ë es U+00EB: 1)
		{"Zoëy", true},             // ancho 4
		{"中文", true},               // ancho 4: cada CJK cuenta 2
		{"中文中文中文中", true},          // 14
		{"中文中文中文中文", false},        // 16
		{"Kai-(Mk)_2", true},       // - ( ) _
		{"Facundo!", false},        // signo
		{"Fa	cundo", false},        // tabulación
	}
	for _, c := range casos {
		if got := validName(c.nombre); got != c.valido {
			t.Errorf("%q: el motor dice %v, el cliente EN %v", c.nombre, got, c.valido)
		}
	}
}
