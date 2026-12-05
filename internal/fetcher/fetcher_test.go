package fetcher

import (
	"bytes"
	"compress/flate"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestExtractLinksAndFilename(t *testing.T) {
	rawHTML := `
		<a href="https://fuckingfast.co/vfbwzk70mrqi#setup_proper.exe">setup</a>
		<a href="https://fuckingfast.co/vfbwzk70mrqi#setup_proper.exe">dup</a>
		(https://fuckingfast.co/f4ebnuxyzl45#GTAV.part001.rar),
	`
	got := ExtractLinks(rawHTML)
	if len(got) != 2 {
		t.Fatalf("expected 2 unique links, got %d: %v", len(got), got)
	}
	if fn := PartFilename(got[0]); fn != "setup_proper.exe" {
		t.Fatalf("unexpected filename: %q", fn)
	}
	if out := SuggestOutputFile("https://fitgirl-repacks.site/grand-theft-auto-v/"); out != "grand-theft-auto-v_links.txt" {
		t.Fatalf("unexpected suggested output file: %q", out)
	}
}

func TestDecryptPrivateBinRoundTrip(t *testing.T) {
	zeros, err := decodeBase58("112")
	if err != nil || len(zeros) != 3 || zeros[0] != 0 || zeros[1] != 0 || zeros[2] != 1 {
		t.Fatalf("decodeBase58 leading zeros failed: %v %v", zeros, err)
	}

	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	b58 := encodeBase58ForTest(key)

	iv := []byte("1234567890123456") // PrivateBin v2 uses 16-byte IV
	salt := []byte("saltsalt")
	adata := []any{
		[]any{
			base64.StdEncoding.EncodeToString(iv),
			base64.StdEncoding.EncodeToString(salt),
			1000, 256, 128, "aes", "gcm", "zlib",
		},
		"plaintext", 0, 0,
	}
	adataBytes, err := json.Marshal(adata)
	if err != nil {
		t.Fatal(err)
	}

	innerJSON := `{"paste":"https://fuckingfast.co/abc12345#game.part1.rar\nhttps://fuckingfast.co/def67890#game.part2.rar"}`
	var compressed bytes.Buffer
	fw, err := flate.NewWriter(&compressed, flate.DefaultCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write([]byte(innerJSON)); err != nil {
		t.Fatal(err)
	}
	if err := fw.Close(); err != nil {
		t.Fatal(err)
	}

	aesKey, err := pbkdf2.Key(sha256.New, string(key), salt, 1000, 32)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, len(iv))
	if err != nil {
		t.Fatal(err)
	}
	ct := gcm.Seal(nil, iv, compressed.Bytes(), adataBytes)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Requested-With") != "JSONHttpRequest" {
			t.Errorf("missing X-Requested-With header")
		}
		phpAData := bytes.ReplaceAll(adataBytes, []byte("/"), []byte(`\/`))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":0,"ct":"` + base64.StdEncoding.EncodeToString(ct) + `","adata":` + string(phpAData) + `}`))
	}))
	defer srv.Close()

	client := NewClient()
	pasteURL := srv.URL + "/?deadbeef#" + b58
	plain, err := client.DecryptPrivateBin(context.Background(), pasteURL)
	if err != nil {
		t.Fatalf("DecryptPrivateBin failed: %v", err)
	}
	links := ExtractLinks(plain)
	if len(links) != 2 || PartFilename(links[1]) != "game.part2.rar" {
		t.Fatalf("unexpected decrypted links: %v", links)
	}
}

func TestLivePastes(t *testing.T) {
	if os.Getenv("LIVE_TEST") != "1" {
		return
	}
	client := NewClient()
	for _, u := range []string{
		"https://paste.fitgirl-repacks.site/?396ebe9f1331dfab#J4SEETBNkc8Nh925pNMRjmHByfb1H8BNJddXLo7TtdXM",
		"https://paste.fitgirl-repacks.site/?5e71ac5bf424ed61#4BFFDy4gguNsgepQkAqAgisQqJ2cBZcDUzQ8zWHqCwgF",
	} {
		res, err := client.Fetch(context.Background(), u)
		if err != nil {
			t.Fatalf("Fetch(%s) failed: %v", u, err)
		}
		if len(res.Links) == 0 {
			t.Fatalf("expected non-empty links from %s", u)
		}
		t.Logf("Decrypted %d links -> %s", len(res.Links), res.OutputFile)
	}
}

func encodeBase58ForTest(b []byte) string {
	var out []byte
	val := make([]byte, len(b))
	copy(val, b)
	zeros := 0
	for zeros < len(val) && val[zeros] == 0 {
		zeros++
	}
	for len(val) > 0 {
		rem := 0
		var next []byte
		for _, c := range val {
			acc := rem*256 + int(c)
			d := acc / 58
			rem = acc % 58
			if len(next) > 0 || d > 0 {
				next = append(next, byte(d))
			}
		}
		out = append(out, base58Alphabet[rem])
		val = next
	}
	for i := 0; i < zeros; i++ {
		out = append(out, '1')
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return string(out)
}
