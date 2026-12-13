package diff

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"batch-regression/internal/ebcdic"
	"batch-regression/internal/layout"
	"batch-regression/internal/numeric"
	"batch-regression/internal/record"
)

func reader(t *testing.T, path string, lrecl int) *record.Reader {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return record.NewReader(bytes.NewReader(data), lrecl)
}

func movimLayout(t *testing.T) *layout.Layout {
	t.Helper()
	l, err := layout.Load("../../testdata/movim.csv", "")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestPorClaveIgnorandoFecha(t *testing.T) {
	res, err := Compare(reader(t, "../../testdata/antes.txt", 0), reader(t, "../../testdata/despues.txt", 0),
		"antes", "despues", Options{Layout: movimLayout(t), Key: []string{"CUENTA"}, Ignore: []string{"fecha-proc"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Equal != 2 || res.Changed != 1 || res.OnlyBefore != 1 || res.OnlyAfter != 1 {
		t.Fatalf("conteos: %+v", res)
	}
	var mod *Detail
	for i := range res.Details {
		if res.Details[i].Kind == "modificado" {
			mod = &res.Details[i]
		}
	}
	if mod == nil || mod.Key != "0000012345" || len(mod.Fields) != 1 {
		t.Fatalf("detalle modificado: %+v", mod)
	}
	if f := mod.Fields[0]; f.Field != "IMPORTE" || f.Before != "1500.75" || f.After != "1500.76" {
		t.Fatalf("campo: %+v", f)
	}
	if len(res.FieldCounts) != 1 || res.FieldCounts[0].Field != "IMPORTE" {
		t.Fatalf("FieldCounts: %+v", res.FieldCounts)
	}
}

func TestSinIgnorarLaFechaCambianTodos(t *testing.T) {
	res, err := Compare(reader(t, "../../testdata/antes.txt", 0), reader(t, "../../testdata/despues.txt", 0),
		"a", "b", Options{Layout: movimLayout(t), Key: []string{"CUENTA"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Equal != 0 || res.Changed != 3 {
		t.Fatalf("conteos: %+v", res)
	}
}

func TestPosicionalSinDiseno(t *testing.T) {
	a := record.NewReader(strings.NewReader("AAAA\nBBBB\nCCCC\n"), 0)
	b := record.NewReader(strings.NewReader("AAAA\r\nBXBB\r\n"), 0)
	res, err := Compare(a, b, "a", "b", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Equal != 1 || res.Changed != 1 || res.OnlyBefore != 1 || res.Same() {
		t.Fatalf("conteos: %+v", res)
	}
	if c := res.Details[0].Fields[0].Column; c != 2 {
		t.Fatalf("columna = %d, quería 2", c)
	}
}

func TestIgualesYMax(t *testing.T) {
	in := "X\nY\n"
	res, err := Compare(record.NewReader(strings.NewReader(in), 0), record.NewReader(strings.NewReader(in), 0), "a", "b", Options{})
	if err != nil || !res.Same() || res.Equal != 2 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	res, _ = Compare(record.NewReader(strings.NewReader("1\n2\n3\n"), 0), record.NewReader(strings.NewReader("4\n5\n6\n"), 0),
		"a", "b", Options{Max: 2})
	if len(res.Details) != 2 || !res.Truncated || res.Changed != 3 {
		t.Fatalf("max: %+v", res)
	}
}

func TestClaveSinDisenoEsError(t *testing.T) {
	_, err := Compare(record.NewReader(strings.NewReader(""), 0), record.NewReader(strings.NewReader(""), 0),
		"a", "b", Options{Key: []string{"X"}})
	if err == nil {
		t.Fatal("se esperaba error")
	}
}

// ebcdicRecord arma un registro del maestro de clientes (diseño CLIENTE.cpy de recordlayout).
func ebcdicRecord(t *testing.T, numero, nombre, saldo string) []byte {
	t.Helper()
	rec := bytes.Repeat([]byte{0x40}, 143)
	put := func(pos int, b []byte) { copy(rec[pos-1:], b) }
	enc := func(s string) []byte {
		b, err := ebcdic.Encode(s, "cp037")
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	put(1, enc(numero))  // CLI-NUMERO 9(10)
	put(11, enc(nombre)) // CLI-NOMBRE X(30)
	p, err := numeric.EncodePacked(saldo, 13, 2, true)
	if err != nil {
		t.Fatal(err)
	}
	put(41, p)               // CLI-SALDO S9(11)V99 COMP-3
	put(48, enc("20261201")) // CLI-FECHA-ALTA
	put(56, []byte{0, 2})    // CLI-CANT-CUENTAS COMP
	return rec
}

func TestEbcdicConDisenoDeRecordlayout(t *testing.T) {
	l, err := layout.Load("../../testdata/cliente.json", "")
	if err != nil {
		t.Fatal(err)
	}
	if l.Length != 143 {
		t.Fatalf("largo = %d", l.Length)
	}
	for _, f := range l.Fields {
		if f.Name == "CLI-FECHA-NUM" {
			t.Fatal("el campo que redefine no debería compararse")
		}
	}
	before := append(ebcdicRecord(t, "0000000001", "PEREZ JUAN", "-1520.75"), ebcdicRecord(t, "0000000002", "GOMEZ ANA", "10.00")...)
	after := append(ebcdicRecord(t, "0000000002", "GOMEZ ANA", "10.00"), ebcdicRecord(t, "0000000001", "PEREZ JUAN", "-1520.76")...)

	res, err := Compare(record.NewReader(bytes.NewReader(before), 143), record.NewReader(bytes.NewReader(after), 143),
		"a", "b", Options{Layout: l, Key: []string{"CLI-NUMERO"}, Decoder: record.Decoder{CodePage: "cp037"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Equal != 1 || res.Changed != 1 {
		t.Fatalf("conteos: %+v", res)
	}
	f := res.Details[0].Fields
	if len(f) != 1 || f[0].Field != "CLI-SALDO" || f[0].Before != "-1520.75" || f[0].After != "-1520.76" {
		t.Fatalf("diferencias: %+v", f)
	}
	if res.Details[0].Key != "1" {
		t.Fatalf("clave = %q", res.Details[0].Key)
	}
}

func TestRegistroIncompleto(t *testing.T) {
	r := record.NewReader(bytes.NewReader(make([]byte, 10)), 4)
	_, _ = r.Next()
	_, _ = r.Next()
	if _, err := r.Next(); err == nil || !strings.Contains(err.Error(), "LRECL") {
		t.Fatalf("err = %v", err)
	}
}
