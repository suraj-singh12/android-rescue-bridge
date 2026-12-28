package wakepush

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func dec(s string) []byte {
	b, err := base64.RawURLEncoding.DecodeString(strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), "\n", ""))
	if err != nil {
		panic(err)
	}
	return b
}

// TestRFC8291Vector reproduces the example of RFC 8291 section 5
// (draft-ietf-webpush-encryption, webpush-wg repository @ffc7521).
func TestRFC8291Vector(t *testing.T) {
	auth := dec("BTBZMqHH6r4Tts7J_aSIgg")
	uaPub := dec("BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4")
	asPriv, err := ecdh.P256().NewPrivateKey(dec("yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	want := dec(`DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27ml
mlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPT
pK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN`)
	got, err := encrypt([]byte("When I grow up, I want to be a watermelon"), uaPub, auth, asPriv, want[:16])
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("mismatch\n got %x\nwant %x", got, want)
	}
}

func TestSendAndValidate(t *testing.T) {
	var hdr http.Header
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hdr = r.Header
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(201)
	}))
	defer srv.Close()
	p, a, err := NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	if err := Send(context.Background(), nil, Target{Endpoint: srv.URL + "/up123", P256dh: p, Auth: a}, time.Hour); err != nil {
		t.Fatal(err)
	}
	if hdr.Get("Content-Encoding") != "aes128gcm" || hdr.Get("Urgency") != "high" || len(body) != 16+4+1+65+1+1+16 {
		t.Fatal(hdr, len(body))
	}
	for _, bad := range []Target{{Endpoint: "http://example.com/x", P256dh: p, Auth: a}, {Endpoint: "https://192.168.1.1/x", P256dh: p, Auth: a},
		{Endpoint: "https://ntfy.sh/up", P256dh: "AAAA", Auth: a}, {Endpoint: "https://u:p@ntfy.sh/x", P256dh: p, Auth: a}} {
		if bad.Validate() == nil {
			t.Error("accepted", bad.Endpoint)
		}
	}
}

// TestSendErrorHidesEndpoint keeps the capability URL out of logged errors.
func TestSendErrorHidesEndpoint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	ep := srv.URL + "/upSECRET123"
	srv.Close() // nothing listens any more
	p, a, _ := NewKeys()
	err := Send(context.Background(), nil, Target{Endpoint: ep, P256dh: p, Auth: a}, time.Hour)
	if err == nil {
		t.Fatal("send to a closed server succeeded")
	}
	if strings.Contains(err.Error(), "upSECRET123") || strings.Contains(err.Error(), srv.URL) {
		t.Fatalf("error reveals the endpoint: %v", err)
	}
}
