package mongoenv

import "testing"

func TestOpenReportsAnUnreachableServer(t *testing.T) {
	t.Setenv("MONGODB_URI", "mongodb://127.0.0.1:1/?connectTimeoutMS=1&serverSelectionTimeoutMS=1")
	if _, _, err := Open(t.Context()); err == nil {
		t.Fatal("expected an error")
	}
}
