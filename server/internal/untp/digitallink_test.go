package untp

import "testing"

func TestParsePathValidAndInvalid(t *testing.T) {
	gtin, lot, serial, err := ParsePath("/01/09506000134352/10/LOT-001/21/SERIAL-001")
	if err != nil {
		t.Fatalf("ParsePath(valid): %v", err)
	}
	if gtin != "09506000134352" || lot != "LOT-001" || serial != "SERIAL-001" {
		t.Fatalf("unexpected parsed values: gtin=%q lot=%q serial=%q", gtin, lot, serial)
	}

	if _, _, _, err = ParsePath("/01/09506000134352/10/LOT-001"); err == nil {
		t.Fatal("expected invalid path shape error")
	}
	if _, _, _, err = ParsePath("/01/not-digits/10/LOT-001/21/SERIAL-001"); err == nil {
		t.Fatal("expected invalid gtin error")
	}
}

func TestURLAndGS1ElementString(t *testing.T) {
	if got := URL("09506000134352", "LOT 001", "SERIAL/001"); got != "/01/09506000134352/10/LOT%20001/21/SERIAL%2F001" {
		t.Fatalf("URL() = %q", got)
	}
	if got := GS1ElementString(" 09506000134352 ", " LOT-42 ", " SERIAL-9 "); got != "(01)09506000134352(10)LOT-42(21)SERIAL-9" {
		t.Fatalf("GS1ElementString() = %q", got)
	}
	if got := GS1ElementString("09506000134352", "", "SERIAL-9"); got != "" {
		t.Fatalf("GS1ElementString(missing lot) = %q, want empty", got)
	}
}

func TestNormalizeGTIN(t *testing.T) {
	got, err := NormalizeGTIN("9506000134352")
	if err != nil {
		t.Fatalf("NormalizeGTIN: %v", err)
	}
	if got != "09506000134352" {
		t.Fatalf("NormalizeGTIN = %q", got)
	}
	if _, err := NormalizeGTIN(""); err == nil {
		t.Fatal("expected required error")
	}
	if _, err := NormalizeGTIN("abc"); err == nil {
		t.Fatal("expected non-digit error")
	}
}

func TestAbsoluteURL(t *testing.T) {
	if got := AbsoluteURL("https://dl.example.com/", "/01/x"); got != "https://dl.example.com/01/x" {
		t.Fatalf("AbsoluteURL = %q", got)
	}
	if got := AbsoluteURL("", "/01/x"); got != "/01/x" {
		t.Fatalf("AbsoluteURL empty base = %q", got)
	}
}

func TestParseChainPath(t *testing.T) {
	gtin, lot, serial, ok, err := ParseChainPath("/01/09506000134352/10/LOT-1/21/S-1/chain")
	if err != nil || !ok || gtin != "09506000134352" || lot != "LOT-1" || serial != "S-1" {
		t.Fatalf("got %q %q %q %v %v", gtin, lot, serial, ok, err)
	}
	if _, _, _, ok, _ := ParseChainPath("/01/09506000134352/10/LOT-1/21/S-1/events"); ok {
		t.Fatal("events path is not a chain path")
	}
	if _, _, _, ok, err := ParseChainPath("/01/bad/10/LOT-1/21/S-1/chain"); !ok || err == nil {
		t.Fatalf("bad gtin: ok=%v err=%v", ok, err)
	}
}
