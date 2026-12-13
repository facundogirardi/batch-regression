package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestCodigosDeSalida(t *testing.T) {
	var out bytes.Buffer
	code, err := run([]string{"../../testdata/antes.txt", "../../testdata/antes.txt"}, &out)
	if err != nil || code != 0 || !strings.Contains(out.String(), "IGUALES") {
		t.Fatalf("iguales: code=%d err=%v\n%s", code, err, out.String())
	}

	out.Reset()
	code, err = run([]string{"../../testdata/antes.txt", "../../testdata/despues.txt",
		"-layout", "../../testdata/movim.csv", "-key", "CUENTA", "-ignore", "FECHA-PROC", "-f", "json"}, &out)
	if err != nil || code != 1 {
		t.Fatalf("diferencias: code=%d err=%v", code, err)
	}
	var res struct {
		Changed int `json:"modificados"`
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil || res.Changed != 1 {
		t.Fatalf("json: %v %+v\n%s", err, res, out.String())
	}

	if code, _ := run([]string{"solo-uno.txt"}, &out); code != 2 {
		t.Fatalf("error de uso: code=%d", code)
	}
	if code, _ := run([]string{"-ebcdic", "cp037", "a", "b"}, &out); code != 2 {
		t.Fatalf("ebcdic sin lrecl: code=%d", code)
	}
}

func TestMiles(t *testing.T) {
	for in, want := range map[int]string{0: "0", 999: "999", 1000: "1.000", 1234567: "1.234.567"} {
		if got := miles(in); got != want {
			t.Errorf("miles(%d) = %q, quería %q", in, got, want)
		}
	}
}

func TestFlagsFirst(t *testing.T) {
	got := strings.Join(flagsFirst([]string{"a", "-key", "K", "b", "-f=json"}), " ")
	if got != "-key K -f=json a b" {
		t.Fatalf("got %q", got)
	}
}
