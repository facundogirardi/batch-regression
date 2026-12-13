package numeric

import "testing"

func TestPackedRoundTrip(t *testing.T) {
	cases := []struct {
		value         string
		digits, scale int
		signed        bool
		hex, decoded  string
	}{
		{"-1520.75", 13, 2, true, "0000000152075D", "-1520.75"},
		{"1520.75", 13, 2, true, "0000000152075C", "1520.75"},
		{"42", 5, 0, false, "00042F", "42"},
		{"0", 3, 2, true, "000C", "0.00"},
		{"-0.05", 5, 2, true, "00005D", "-0.05"},
		{"7.5", 4, 1, true, "00075C", "7.5"},
	}
	for _, c := range cases {
		b, err := EncodePacked(c.value, c.digits, c.scale, c.signed)
		if err != nil {
			t.Fatalf("%s: %v", c.value, err)
		}
		if got := hexs(b); got != c.hex {
			t.Errorf("EncodePacked(%s) = %s, quiero %s", c.value, got, c.hex)
		}
		v, err := DecodePacked(b, c.scale)
		if err != nil || v != c.decoded {
			t.Errorf("DecodePacked(%s) = %q, %v; quiero %q", c.hex, v, err, c.decoded)
		}
	}
}

func TestPackedErrores(t *testing.T) {
	if _, err := DecodePacked([]byte{0x1A, 0x3C}, 0); err == nil {
		t.Error("nibble de signo A en posición de dígito debería fallar")
	}
	if _, err := DecodePacked([]byte{0x12, 0x34}, 0); err == nil {
		t.Error("signo 4 inválido debería fallar")
	}
	if _, err := EncodePacked("123456", 5, 0, true); err == nil {
		t.Error("desborde debería fallar")
	}
	if _, err := EncodePacked("1.234", 5, 2, true); err == nil {
		t.Error("decimales de más deberían fallar")
	}
	if _, err := EncodePacked("-1", 5, 0, false); err == nil {
		t.Error("negativo sin signo debería fallar")
	}
	if _, err := EncodePacked("12a", 5, 0, true); err == nil {
		t.Error("no numérico debería fallar")
	}
}

func TestZoned(t *testing.T) {
	cases := []struct {
		in     []byte
		scale  int
		ebcdic bool
		want   string
	}{
		{[]byte{0xF0, 0xF1, 0xF2, 0xC3}, 0, true, "123"},
		{[]byte{0xF0, 0xF1, 0xF2, 0xD3}, 2, true, "-1.23"},
		{[]byte{0x40, 0xF5, 0xF0}, 0, true, "50"},
		{[]byte("00123"), 1, false, "12.3"},
		{[]byte("0012L"), 0, false, "-123"},
		{[]byte("0012C"), 0, false, "123"},
		{[]byte("000{"), 0, false, "0"},
	}
	for _, c := range cases {
		got, err := DecodeZoned(c.in, c.scale, c.ebcdic)
		if err != nil || got != c.want {
			t.Errorf("DecodeZoned(% X) = %q, %v; quiero %q", c.in, got, err, c.want)
		}
	}
	if _, err := DecodeZoned([]byte{0xC1, 0xF2}, 0, true); err == nil {
		t.Error("zona C en un byte que no es el último debería fallar")
	}
}

func TestBinary(t *testing.T) {
	cases := []struct {
		in     []byte
		signed bool
		scale  int
		want   string
	}{
		{[]byte{0x00, 0x02}, true, 0, "2"},
		{[]byte{0xFF, 0xFE}, true, 0, "-2"},
		{[]byte{0xFF, 0xFE}, false, 0, "65534"},
		{[]byte{0x00, 0x00, 0x30, 0x39}, true, 2, "123.45"},
		{[]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}, true, 0, "-1"},
	}
	for _, c := range cases {
		got, err := DecodeBinary(c.in, c.signed, c.scale)
		if err != nil || got != c.want {
			t.Errorf("DecodeBinary(% X) = %q, %v; quiero %q", c.in, got, err, c.want)
		}
	}
	if _, err := DecodeBinary([]byte{1, 2, 3}, true, 0); err == nil {
		t.Error("3 bytes debería fallar")
	}
}

func hexs(b []byte) string {
	const d = "0123456789ABCDEF"
	out := make([]byte, 0, len(b)*2)
	for _, x := range b {
		out = append(out, d[x>>4], d[x&15])
	}
	return string(out)
}
