package untp

import (
	"strings"
	"testing"
)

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
	for _, tc := range []struct{ base, link, want string }{
		{"https://dl.example.com/", "/01/x", "https://dl.example.com/01/x"},
		{"", "/01/x", "/01/x"},
		{"https://dl.example.com", ".other.example/01/x", "https://dl.example.com/.other.example/01/x"},
		{"https://dl.example.com", "@other.example/01/x", "https://dl.example.com/@other.example/01/x"},
		{"https://dl.example.com", "https://other.example/01/x", "https://dl.example.com/https://other.example/01/x"},
		{"", "//other.example/01/x", "/other.example/01/x"},
	} {
		if got := AbsoluteURL(tc.base, tc.link); got != tc.want {
			t.Errorf("AbsoluteURL(%q, %q) = %q, want %q", tc.base, tc.link, got, tc.want)
		}
	}
}

func TestParseAddressKeepsWhatFollowsTheIdentity(t *testing.T) {
	gtin, lot, serial, below, err := ParseAddress("/01/09506000134352/10/LOT-1/21/S-1/chain")
	if err != nil || gtin != "09506000134352" || lot != "LOT-1" || serial != "S-1" || below != "chain" {
		t.Fatalf("got %q %q %q %q %v", gtin, lot, serial, below, err)
	}
	if _, _, _, below, err := ParseAddress("/01/09506000134352/10/LOT-1/21/S-1/a/b/"); err != nil || below != "a/b" {
		t.Fatalf("below = %q, %v", below, err)
	}
	if _, _, _, _, err := ParseAddress("/01/bad/10/LOT-1/21/S-1/chain"); err == nil {
		t.Fatal("expected invalid gtin error")
	}
	if _, _, _, err := ParsePath("/01/09506000134352/10/LOT-1/21/S-1/chain"); err == nil {
		t.Fatal("a Passport path has nothing after the serial")
	}
}

func TestURLRoundTripsEveryLot(t *testing.T) {
	for _, lot := range []string{"A/B", "50%", "A%2FB", ".", "..", "a b", "a?b#c"} {
		link := URL("09506000134352", lot, lot)
		for _, segment := range strings.Split(link, "/") {
			if segment == "." || segment == ".." {
				t.Errorf("URL(%q) = %q, which a server or a browser rewrites", lot, link)
			}
		}
		_, gotLot, gotSerial, err := ParsePath(link)
		if err != nil || gotLot != lot || gotSerial != lot {
			t.Errorf("ParsePath(%q) = %q %q %v, want %q", link, gotLot, gotSerial, err, lot)
		}
	}
}
