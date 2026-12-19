package signature

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"net/url"
	"regexp"
	"slices"
)

// Algorithm is the hash function of the HMAC signature.
type Algorithm string

const (
	// SHA1 signatures are 40 hexadecimal characters long, kept for the existing clients.
	SHA1 Algorithm = "sha1"
	// SHA256 signatures are 64 hexadecimal characters long.
	SHA256 Algorithm = "sha256"
)

// Algorithms are the supported algorithms.
var Algorithms = []Algorithm{SHA1, SHA256}

var signRegex = regexp.MustCompile("&?sig=[^&]*")

func (a Algorithm) hash() func() hash.Hash {
	if a == SHA256 {
		return sha256.New
	}
	return sha1.New
}

// algorithmOf returns the algorithm of a signature from its length.
func algorithmOf(sig string) (Algorithm, bool) {
	switch len(sig) {
	case hex.EncodedLen(sha1.Size):
		return SHA1, true
	case hex.EncodedLen(sha256.Size):
		return SHA256, true
	}
	return "", false
}

// ParseAlgorithms validates algorithm names, all the algorithms when names is empty.
func ParseAlgorithms(names []string) ([]Algorithm, error) {
	if len(names) == 0 {
		return Algorithms, nil
	}
	algorithms := make([]Algorithm, 0, len(names))
	for _, name := range names {
		algorithm := Algorithm(name)
		if !slices.Contains(Algorithms, algorithm) {
			return nil, fmt.Errorf("unknown signature algorithm %q, available algorithms are %v", name, Algorithms)
		}
		algorithms = append(algorithms, algorithm)
	}
	return algorithms, nil
}

// VerifyParameters encodes map parameters with a key and returns if parameters match signature
func VerifyParameters(key string, qs map[string]any) bool {
	return VerifyParametersWith(key, qs, Algorithms)
}

// VerifyParametersWith is VerifyParameters for the signatures made with one of algorithms.
func VerifyParametersWith(key string, qs map[string]any, algorithms []Algorithm) bool {
	params := url.Values{}

	for k, v := range qs {
		s, ok := v.(string)
		if ok {
			params.Set(k, s)
			continue
		}

		l, ok := v.([]string)
		if ok {
			for i := range l {
				params.Add(k, l[i])
			}
		}
	}

	return VerifySignWith(key, params.Encode(), algorithms)
}

// Sign encodes query string using a key, with HMAC-SHA1
func Sign(key string, qs string) string {
	return SignWith(SHA1, key, qs)
}

// SignWith encodes query string using a key and an algorithm
func SignWith(algorithm Algorithm, key string, qs string) string {
	mac := hmac.New(algorithm.hash(), []byte(key))
	mac.Write([]byte(qs))

	return hex.EncodeToString(mac.Sum(nil))
}

// SignRaw signs a raw query string, whatever the order of its parameters,
// the way the server verifies it: parameters sorted by key
func SignRaw(key string, queryString string) (string, error) {
	return SignRawWith(SHA1, key, queryString)
}

// SignRawWith encodes raw query string (not sorted) using a key and an algorithm
func SignRawWith(algorithm Algorithm, key string, queryString string) (string, error) {
	values, err := url.ParseQuery(queryString)
	if err != nil {
		return "", err
	}

	return SignWith(algorithm, key, values.Encode()), nil
}

// AppendSign appends the signature of the query string, as given, to it:
// the query string must already be sorted by key, see AppendSignRaw
func AppendSign(key string, qs string) string {
	return AppendSignWith(SHA1, key, qs)
}

// AppendSignWith appends the signature made with algorithm of the query
// string, as given, to it: the query string must already be sorted by key,
// see AppendSignRawWith
func AppendSignWith(algorithm Algorithm, key string, qs string) string {
	return AppendSig(qs, SignWith(algorithm, key, qs))
}

// AppendSignRaw appends to a raw query string, whatever the order of its
// parameters, the HMAC-SHA1 signature the server expects
func AppendSignRaw(key string, queryString string) (string, error) {
	return AppendSignRawWith(SHA1, key, queryString)
}

// AppendSignRawWith appends to a raw query string, whatever the order of its
// parameters, the signature made with algorithm the server expects
func AppendSignRawWith(algorithm Algorithm, key string, queryString string) (string, error) {
	sig, err := SignRawWith(algorithm, key, queryString)
	if err != nil {
		return "", err
	}

	return AppendSig(queryString, sig), nil
}

// AppendSig appends an already computed signature to a query string
func AppendSig(qs string, sig string) string {
	params := url.Values{}
	params.Add("sig", sig)

	return fmt.Sprintf("%s&%s", qs, params.Encode())
}

// VerifySign extracts the signature and compare it with query string
func VerifySign(key string, qs string) bool {
	return VerifySignWith(key, qs, Algorithms)
}

// VerifySignWith is VerifySign for the signatures made with one of algorithms.
func VerifySignWith(key string, qs string, algorithms []Algorithm) bool {
	values, _ := url.ParseQuery(qs)
	sig := values.Get("sig")

	algorithm, ok := algorithmOf(sig)
	if !ok || !slices.Contains(algorithms, algorithm) {
		return false
	}

	expected := SignWith(algorithm, key, signRegex.ReplaceAllString(qs, ""))

	// constant time comparison, so that the signature cannot be guessed from the response time
	return hmac.Equal([]byte(sig), []byte(expected))
}
