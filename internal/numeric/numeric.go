// Package numeric decodifica y codifica los formatos numéricos de mainframe:
// empaquetado (COMP-3), zoned (DISPLAY con signo en la zona) y binario (COMP).
//
// Los valores se devuelven como texto decimal exacto ("-1234.56") para no
// perder precisión con float64: en banca un centavo de diferencia es un bug.
package numeric

import (
	"encoding/binary"
	"fmt"
	"math/big"
	"strings"
)

// DecodePacked decodifica un campo COMP-3. scale es la cantidad de decimales implícitos (la V del PIC).
func DecodePacked(b []byte, scale int) (string, error) {
	if len(b) == 0 {
		return "", fmt.Errorf("campo empaquetado vacío")
	}
	var digits strings.Builder
	for i, x := range b {
		hi, lo := x>>4, x&0x0F
		if hi > 9 {
			return "", fmt.Errorf("byte %d (%02X): nibble %X no es un dígito", i, x, hi)
		}
		digits.WriteByte('0' + hi)
		if i == len(b)-1 {
			neg, err := packedSign(lo)
			if err != nil {
				return "", fmt.Errorf("byte %d (%02X): %w", i, x, err)
			}
			return format(digits.String(), scale, neg), nil
		}
		if lo > 9 {
			return "", fmt.Errorf("byte %d (%02X): nibble %X no es un dígito", i, x, lo)
		}
		digits.WriteByte('0' + lo)
	}
	panic("inalcanzable")
}

func packedSign(n byte) (neg bool, err error) {
	switch n {
	case 0xC, 0xF, 0xA, 0xE:
		return false, nil
	case 0xD, 0xB:
		return true, nil
	}
	return false, fmt.Errorf("nibble de signo %X inválido", n)
}

// EncodePacked codifica value (por ejemplo "-1234.56") como COMP-3 de digits dígitos con scale decimales.
// Si signed es false el nibble de signo es F (sin signo), si no C o D.
func EncodePacked(value string, digits, scale int, signed bool) ([]byte, error) {
	neg, intDigits, err := normalize(value, digits, scale)
	if err != nil {
		return nil, err
	}
	if neg && !signed {
		return nil, fmt.Errorf("valor negativo en un campo sin signo")
	}
	size := digits/2 + 1
	// Rellenar a izquierda hasta size*2-1 dígitos.
	s := strings.Repeat("0", size*2-1-len(intDigits)) + intDigits
	out := make([]byte, size)
	for i := 0; i < size; i++ {
		hi := s[2*i] - '0'
		var lo byte
		if i == size-1 {
			switch {
			case !signed:
				lo = 0xF
			case neg:
				lo = 0xD
			default:
				lo = 0xC
			}
		} else {
			lo = s[2*i+1] - '0'
		}
		out[i] = hi<<4 | lo
	}
	return out, nil
}

// DecodeZoned decodifica un numérico DISPLAY. Con ebcdic, la zona del último byte indica el signo
// (C/F positivo, D negativo). En ASCII se aceptan dígitos y sobrepunzado ({ A-I positivo, } J-R negativo).
func DecodeZoned(b []byte, scale int, ebcdic bool) (string, error) {
	if len(b) == 0 {
		return "", fmt.Errorf("campo zoned vacío")
	}
	var digits strings.Builder
	neg := false
	for i, x := range b {
		last := i == len(b)-1
		if ebcdic {
			zone, d := x>>4, x&0x0F
			if x == 0x40 && !last { // espacios a izquierda: tolerados como ceros
				digits.WriteByte('0')
				continue
			}
			if d > 9 {
				return "", fmt.Errorf("byte %d (%02X) no es un dígito zoned", i, x)
			}
			switch {
			case zone == 0xF:
			case last && (zone == 0xC || zone == 0xA || zone == 0xE):
			case last && (zone == 0xD || zone == 0xB):
				neg = true
			default:
				return "", fmt.Errorf("byte %d (%02X): zona %X inválida", i, x, zone)
			}
			digits.WriteByte('0' + d)
			continue
		}
		switch {
		case x >= '0' && x <= '9':
			digits.WriteByte(x)
		case x == ' ' && !last:
			digits.WriteByte('0')
		case last && x == '{':
			digits.WriteByte('0')
		case last && x >= 'A' && x <= 'I':
			digits.WriteByte('1' + x - 'A')
		case last && x == '}':
			digits.WriteByte('0')
			neg = true
		case last && x >= 'J' && x <= 'R':
			digits.WriteByte('1' + x - 'J')
			neg = true
		default:
			return "", fmt.Errorf("byte %d (%q) no es un dígito", i, x)
		}
	}
	return format(digits.String(), scale, neg), nil
}

// DecodeBinary decodifica un COMP/COMP-4/COMP-5 big-endian de 2, 4 u 8 bytes.
func DecodeBinary(b []byte, signed bool, scale int) (string, error) {
	var n *big.Int
	switch len(b) {
	case 2:
		if signed {
			n = big.NewInt(int64(int16(binary.BigEndian.Uint16(b))))
		} else {
			n = new(big.Int).SetUint64(uint64(binary.BigEndian.Uint16(b)))
		}
	case 4:
		if signed {
			n = big.NewInt(int64(int32(binary.BigEndian.Uint32(b))))
		} else {
			n = new(big.Int).SetUint64(uint64(binary.BigEndian.Uint32(b)))
		}
	case 8:
		if signed {
			n = big.NewInt(int64(binary.BigEndian.Uint64(b)))
		} else {
			n = new(big.Int).SetUint64(binary.BigEndian.Uint64(b))
		}
	default:
		return "", fmt.Errorf("binario de %d bytes no soportado (2, 4 u 8)", len(b))
	}
	s := n.String()
	neg := strings.HasPrefix(s, "-")
	return format(strings.TrimPrefix(s, "-"), scale, neg), nil
}

// format arma "-123.45" a partir de dígitos sin signo y la escala.
func format(digits string, scale int, neg bool) string {
	digits = strings.TrimLeft(digits, "0")
	if scale > 0 {
		if len(digits) <= scale {
			digits = strings.Repeat("0", scale-len(digits)+1) + digits
		}
		digits = digits[:len(digits)-scale] + "." + digits[len(digits)-scale:]
	}
	if digits == "" {
		digits = "0"
	}
	if neg && strings.Trim(digits, "0.") != "" {
		return "-" + digits
	}
	return digits
}

// normalize valida value y devuelve sus dígitos sin punto, con exactamente scale decimales.
func normalize(value string, digits, scale int) (neg bool, out string, err error) {
	v := strings.TrimSpace(value)
	if strings.HasPrefix(v, "-") {
		neg, v = true, v[1:]
	} else {
		v = strings.TrimPrefix(v, "+")
	}
	intPart, frac, _ := strings.Cut(v, ".")
	if intPart == "" && frac == "" {
		return false, "", fmt.Errorf("valor %q vacío", value)
	}
	for _, c := range intPart + frac {
		if c < '0' || c > '9' {
			return false, "", fmt.Errorf("valor %q no es numérico", value)
		}
	}
	if len(frac) > scale {
		if strings.Trim(frac[scale:], "0") != "" {
			return false, "", fmt.Errorf("valor %q tiene más de %d decimales", value, scale)
		}
		frac = frac[:scale]
	}
	frac += strings.Repeat("0", scale-len(frac))
	all := strings.TrimLeft(intPart+frac, "0")
	if len(all) > digits {
		return false, "", fmt.Errorf("valor %q no entra en %d dígitos", value, digits)
	}
	if all == "" {
		neg = false
	}
	return neg, all, nil
}
