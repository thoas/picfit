package signature

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
)

var signRegex = regexp.MustCompile("&?sig=[^&]*")

// VerifyParameters encodes map parameters with a key and returns if parameters match signature
func VerifyParameters(key string, qs map[string]any) bool {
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

	return VerifySign(key, params.Encode())
}

// Sign encodes query string using a key
func Sign(key string, qs string) string {
	mac := hmac.New(sha1.New, []byte(key))
	mac.Write([]byte(qs))

	byteArray := mac.Sum(nil)

	return hex.EncodeToString(byteArray)
}

// SignRaw signs a raw query string, whatever the order of its parameters,
// the way the server verifies it: parameters sorted by key
func SignRaw(key string, queryString string) (string, error) {
	values, err := url.ParseQuery(queryString)
	if err != nil {
		return "", err
	}

	return Sign(key, values.Encode()), nil
}

// AppendSign appends the signature of the query string, as given, to it:
// the query string must already be sorted by key, see AppendSignRaw
func AppendSign(key string, qs string) string {
	return appendSig(qs, Sign(key, qs))
}

// AppendSignRaw appends to a raw query string, whatever the order of its
// parameters, the signature the server expects
func AppendSignRaw(key string, queryString string) (string, error) {
	sig, err := SignRaw(key, queryString)
	if err != nil {
		return "", err
	}

	return appendSig(queryString, sig), nil
}

func appendSig(qs string, sig string) string {
	params := url.Values{}
	params.Add("sig", sig)

	return fmt.Sprintf("%s&%s", qs, params.Encode())
}

// VerifySign extracts the signature and compare it with query string
func VerifySign(key string, qs string) bool {
	unsignedQueryString := signRegex.ReplaceAllString(qs, "")

	sign := Sign(key, unsignedQueryString)
	values, _ := url.ParseQuery(qs)

	return values.Get("sig") == sign
}
