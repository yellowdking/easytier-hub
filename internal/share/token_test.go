package share

import "testing"

func TestEncodeDecodeRoundTrip(t *testing.T) {
	in := JoinPayload{
		InstanceName:  "nc",
		NetworkName:   "office-mesh",
		NetworkSecret: "AbCdEfGh12345678",
		Peers:         []string{"tcp://1.2.3.4:11010", "udp://1.2.3.4:11010"},
	}
	tok, err := Encode(in)
	if err != nil {
		t.Fatalf("encode failed: %v", err)
	}
	out, err := Decode(tok)
	if err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if out.InstanceName != "nc" || out.NetworkName != in.NetworkName || out.NetworkSecret != in.NetworkSecret || len(out.Peers) != 2 {
		t.Fatalf("mismatch: got %+v, want %+v", out, in)
	}
}

func TestDecodeRejectsInvalidToken(t *testing.T) {
	if _, err := Decode("not-a-token"); err == nil {
		t.Fatal("expected error for invalid prefix")
	}
	if _, err := Decode("ethub://v1.!!!invalid!!!"); err == nil {
		t.Fatal("expected error for invalid base64")
	}
}
