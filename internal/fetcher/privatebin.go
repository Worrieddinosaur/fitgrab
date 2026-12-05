package fetcher

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
)

const base58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

// DecryptPrivateBin fetches and decrypts a PrivateBin v2 paste URL (?pasteid#base58key).
func (c *Client) DecryptPrivateBin(ctx context.Context, pasteURL string) (string, error) {
	pasteURL = strings.TrimSpace(pasteURL)
	qIdx := strings.IndexByte(pasteURL, '?')
	hIdx := strings.IndexByte(pasteURL, '#')
	if qIdx < 0 || hIdx < 0 || hIdx < qIdx {
		return "", errors.New("URL do paste deve conter ?pasteid#key")
	}

	base := strings.TrimRight(pasteURL[:qIdx], "/")
	rawQuery, _, _ := strings.Cut(pasteURL[qIdx+1:hIdx], "&")
	pasteID := strings.TrimPrefix(rawQuery, "pasteid=")
	rawKey, _, _ := strings.Cut(pasteURL[hIdx+1:], "&")
	keyB58 := strings.TrimSpace(rawKey)

	key, err := decodeBase58(keyB58)
	if err != nil {
		return "", fmt.Errorf("chave base58 inválida: %w", err)
	}
	if len(key) < 32 {
		padded := make([]byte, 32)
		copy(padded[32-len(key):], key)
		key = padded
	}
	if len(key) != 32 {
		return "", fmt.Errorf("tamanho de chave inválido: %d (esperado 32)", len(key))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/?"+pasteID, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", c.userAgent())
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Requested-With", "JSONHttpRequest")

	res, err := c.httpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d ao buscar paste", res.StatusCode)
	}

	var data struct {
		Status  int    `json:"status"`
		Message string `json:"message"`
		CT      string `json:"ct"`
		AData   []any  `json:"adata"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBodyBytes)).Decode(&data); err != nil {
		return "", fmt.Errorf("resposta inválida do PrivateBin: %w", err)
	}
	if data.Status != 0 {
		return "", fmt.Errorf("erro da API do paste: %s", data.Message)
	}
	if len(data.AData) == 0 {
		return "", errors.New("formato adata inválido no paste")
	}
	spec, ok := data.AData[0].([]any)
	if !ok || len(spec) < 8 {
		return "", errors.New("parâmetros criptográficos inválidos no paste")
	}

	ivB64, _ := spec[0].(string)
	saltB64, _ := spec[1].(string)
	iterFloat, _ := spec[2].(float64)
	keyBitsFloat, _ := spec[3].(float64)
	tagBitsFloat, _ := spec[4].(float64)
	compression, _ := spec[7].(string)

	iv, err := base64.StdEncoding.DecodeString(ivB64)
	if err != nil {
		return "", fmt.Errorf("IV inválido: %w", err)
	}
	salt, err := base64.StdEncoding.DecodeString(saltB64)
	if err != nil {
		return "", fmt.Errorf("salt inválido: %w", err)
	}
	ciphertext, err := base64.StdEncoding.DecodeString(data.CT)
	if err != nil {
		return "", fmt.Errorf("ciphertext inválido: %w", err)
	}

	// PrivateBin computes AAD via browser JSON.stringify(adata); PHP's API escapes '/' as '\/',
	// so re-encoding the parsed slice without HTML escaping reproduces the exact AAD bytes.
	var aadBuf bytes.Buffer
	enc := json.NewEncoder(&aadBuf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(data.AData); err != nil {
		return "", err
	}
	aadBytes := bytes.TrimRight(aadBuf.Bytes(), "\n")

	aesKey, err := pbkdf2.Key(sha256.New, string(key), salt, int(iterFloat), int(keyBitsFloat)/8)
	if err != nil {
		return "", fmt.Errorf("erro no PBKDF2: %w", err)
	}
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return "", err
	}

	var gcm cipher.AEAD
	if len(iv) == 12 && int(tagBitsFloat) > 0 && int(tagBitsFloat)/8 != 16 {
		gcm, err = cipher.NewGCMWithTagSize(block, int(tagBitsFloat)/8)
	} else {
		gcm, err = cipher.NewGCMWithNonceSize(block, len(iv))
	}
	if err != nil {
		return "", err
	}

	plain, err := gcm.Open(nil, iv, ciphertext, aadBytes)
	if err != nil {
		return "", fmt.Errorf("falha ao descriptografar paste: %w", err)
	}

	switch compression {
	case "zlib":
		decompressed, err := inflateRawOrZlib(plain)
		if err != nil {
			return "", fmt.Errorf("falha ao descomprimir paste: %w", err)
		}
		plain = decompressed
	case "", "none":
	default:
		return "", fmt.Errorf("compressão não suportada: %s", compression)
	}

	var payload struct {
		Paste string `json:"paste"`
	}
	if err := json.Unmarshal(plain, &payload); err != nil {
		return "", fmt.Errorf("JSON interno do paste inválido: %w", err)
	}
	return payload.Paste, nil
}

func decodeBase58(s string) ([]byte, error) {
	if s == "" {
		return nil, errors.New("string base58 vazia")
	}
	n := big.NewInt(0)
	radix := big.NewInt(58)
	for i := 0; i < len(s); i++ {
		idx := strings.IndexByte(base58Alphabet, s[i])
		if idx < 0 {
			return nil, fmt.Errorf("caractere base58 inválido %q", s[i])
		}
		n.Mul(n, radix)
		n.Add(n, big.NewInt(int64(idx)))
	}
	leadingZeros := 0
	for leadingZeros < len(s) && s[leadingZeros] == '1' {
		leadingZeros++
	}
	raw := n.Bytes()
	out := make([]byte, leadingZeros+len(raw))
	copy(out[leadingZeros:], raw)
	return out, nil
}

func inflateRawOrZlib(data []byte) ([]byte, error) {
	fr := flate.NewReader(bytes.NewReader(data))
	out, err := io.ReadAll(fr)
	_ = fr.Close()
	if err == nil {
		return out, nil
	}
	zr, zerr := zlib.NewReader(bytes.NewReader(data))
	if zerr != nil {
		return nil, err
	}
	defer func() { _ = zr.Close() }()
	return io.ReadAll(zr)
}
