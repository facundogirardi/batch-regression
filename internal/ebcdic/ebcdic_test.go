package ebcdic

import (
	"bytes"
	"testing"
)

func TestDecodeEncode(t *testing.T) {
	ebc := []byte{0xC7, 0xC9, 0xD9, 0xC1, 0xD9, 0xC4, 0xC9, 0x40, 0xF1, 0xF2}
	s, err := Decode(ebc, "")
	if err != nil || s != "GIRARDI 12" {
		t.Fatalf("Decode = %q, %v", s, err)
	}
	back, err := Encode(s, "cp037")
	if err != nil || !bytes.Equal(back, ebc) {
		t.Fatalf("Encode = % X, %v", back, err)
	}
	for _, cp := range CodePages() {
		got, err := Encode("Año ñandú", cp)
		if err != nil {
			t.Fatalf("%s: %v", cp, err)
		}
		if s, _ := Decode(got, cp); s != "Año ñandú" {
			t.Errorf("%s: ida y vuelta = %q", cp, s)
		}
	}
}

func TestErrores(t *testing.T) {
	if _, err := Decode([]byte{0x40}, "cp500x"); err == nil {
		t.Error("code page inexistente debería fallar")
	}
	if _, err := Encode("😀", "cp037"); err == nil {
		t.Error("emoji no representable debería fallar")
	}
	if _, err := Encode("€", "cp1140"); err != nil {
		t.Errorf("cp1140 tiene euro: %v", err)
	}
	if _, err := Decode([]byte{0x40}, "IBM-1047"); err != nil {
		t.Errorf("alias IBM-1047: %v", err)
	}
}
