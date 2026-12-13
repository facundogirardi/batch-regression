// Package ebcdic convierte entre EBCDIC y texto Unicode usando las code pages
// más comunes de z/OS.
package ebcdic

import (
	"fmt"
	"sort"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

// Default es la code page por defecto (US/Canada, la más usada en z/OS).
const Default = "cp037"

var pages = map[string]*charmap.Charmap{
	"cp037":  charmap.CodePage037,
	"cp1047": charmap.CodePage1047,
	"cp1140": charmap.CodePage1140,
}

var aliases = map[string]string{
	"037": "cp037", "ibm037": "cp037", "ibm-037": "cp037",
	"1047": "cp1047", "ibm1047": "cp1047", "ibm-1047": "cp1047",
	"1140": "cp1140", "ibm1140": "cp1140", "ibm-1140": "cp1140",
}

// CodePages devuelve las code pages soportadas.
func CodePages() []string {
	out := make([]string, 0, len(pages))
	for k := range pages {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func lookup(name string) (*charmap.Charmap, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		n = Default
	}
	if a, ok := aliases[n]; ok {
		n = a
	}
	cm, ok := pages[n]
	if !ok {
		return nil, fmt.Errorf("code page %q no soportada (usar %s)", name, strings.Join(CodePages(), ", "))
	}
	return cm, nil
}

// Decode convierte bytes EBCDIC en texto.
func Decode(b []byte, codepage string) (string, error) {
	cm, err := lookup(codepage)
	if err != nil {
		return "", err
	}
	out, err := cm.NewDecoder().Bytes(b)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// Encode convierte texto a EBCDIC. Falla si hay caracteres que la code page no representa.
func Encode(s string, codepage string) ([]byte, error) {
	cm, err := lookup(codepage)
	if err != nil {
		return nil, err
	}
	out, err := cm.NewEncoder().Bytes([]byte(s))
	if err != nil {
		return nil, fmt.Errorf("el texto tiene caracteres que %s no representa", codepage)
	}
	return out, nil
}
