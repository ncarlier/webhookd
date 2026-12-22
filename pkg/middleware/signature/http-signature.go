package signature

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-fed/httpsig"
	"github.com/ncarlier/webhookd/pkg/truststore"
)

// HTTPSignatureHandler validate request HTTP signature
func HTTPSignatureHandler(r *http.Request, ts truststore.TrustStore) error {
	verifier, err := httpsig.NewVerifier(r)
	if err != nil {
		return err
	}
	pubkeyID := verifier.KeyId()
	pubkey := ts.GetPublicKey(pubkeyID)
	if pubkey == nil {
		return fmt.Errorf("public key not found: %s", pubkeyID)
	}
	// TODO dynamic algo
	err = verifier.Verify(pubkey, httpsig.RSA_SHA256)
	if err != nil {
		return err
	}

	signedHeaders, sigValue, err := parseSignatureHeader(r)
	if err != nil {
		return err
	}

	// Validate Date header freshness (replay protection)
	dateStr := r.Header.Get("Date")
	if dateStr == "" {
		return errors.New("missing date header")
	}
	if !containsHeader(signedHeaders, "date") {
		return errors.New("date header must be signed")
	}
	reqTime, err := http.ParseTime(dateStr)
	if err != nil {
		return errors.New("invalid date header")
	}
	now := time.Now()
	diff := now.Sub(reqTime)
	if diff > DefaultTimestampTolerance || diff < -DefaultTimestampTolerance {
		return errors.New("date header is expired or out of bounds")
	}

	// Read and restore request body
	var bodyBytes []byte
	if r.Body != nil {
		bodyBytes, err = io.ReadAll(r.Body)
		if err != nil {
			return fmt.Errorf("unable to read request body: %w", err)
		}
		_ = r.Body.Close()
		r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	}

	// Validate Digest
	if len(bodyBytes) > 0 {
		if !containsHeader(signedHeaders, "digest") {
			return errors.New("digest header must be signed when body is present")
		}
		digestHeader := strings.Join(r.Header.Values("Digest"), ",")
		if err := verifyDigest(digestHeader, bodyBytes); err != nil {
			return err
		}
	} else if len(r.Header.Values("Digest")) > 0 {
		digestHeader := strings.Join(r.Header.Values("Digest"), ",")
		if err := verifyDigest(digestHeader, bodyBytes); err != nil {
			return err
		}
	}

	// Replay cache check
	if sigValue != "" {
		expiry := reqTime.Add(DefaultTimestampTolerance)
		if now.After(expiry) {
			expiry = now.Add(DefaultTimestampTolerance)
		}
		if !defaultReplayCache.checkAndAdd(sigValue, expiry, now) {
			return errors.New("replay attack detected: signature already used")
		}
	}

	return nil
}

func parseSignatureHeader(r *http.Request) (headers []string, sigValue string, err error) {
	s := r.Header.Get("Signature")
	if s == "" {
		a := r.Header.Get("Authorization")
		if strings.HasPrefix(strings.ToLower(a), "signature ") {
			s = strings.TrimSpace(a[len("Signature "):])
		}
	}
	if s == "" {
		return nil, "", errors.New("missing signature header")
	}

	params := strings.Split(s, ",")
	for _, p := range params {
		kv := strings.SplitN(p, "=", 2)
		if len(kv) != 2 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(kv[0]))
		v := strings.Trim(strings.TrimSpace(kv[1]), "\"")
		switch k {
		case "headers":
			fields := strings.Fields(v)
			for _, f := range fields {
				headers = append(headers, strings.ToLower(f))
			}
		case "signature":
			sigValue = v
		}
	}

	// Draft-cavage specification: if headers parameter is omitted, default is "date".
	if len(headers) == 0 {
		headers = []string{"date"}
	}

	return headers, sigValue, nil
}

func containsHeader(headers []string, target string) bool {
	for _, h := range headers {
		if strings.EqualFold(h, target) {
			return true
		}
	}
	return false
}

func verifyDigest(digestHeader string, bodyBytes []byte) error {
	if digestHeader == "" {
		return errors.New("missing digest header")
	}

	parts := strings.Split(digestHeader, ",")
	verified := false
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			return fmt.Errorf("malformed digest header: %s", part)
		}
		algo := strings.ToUpper(strings.TrimSpace(kv[0]))
		expected := strings.Trim(strings.TrimSpace(kv[1]), "\"")

		var h hash.Hash
		switch algo {
		case "SHA-256":
			h = sha256.New()
		case "SHA-512":
			h = sha512.New()
		default:
			continue
		}

		h.Write(bodyBytes)
		calculated := base64.StdEncoding.EncodeToString(h.Sum(nil))
		if subtle.ConstantTimeCompare([]byte(calculated), []byte(expected)) != 1 {
			return errors.New("digest mismatch: request body does not match digest header")
		}
		verified = true
	}

	if !verified {
		return errors.New("no supported digest algorithm found in digest header")
	}

	return nil
}
