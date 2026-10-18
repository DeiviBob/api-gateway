package apikeys

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"testing"
)

var keyFormat = regexp.MustCompile(`^gw_[0-9a-f]{64}$`)

func TestCA_21_1_KeyFormatAndHash(t *testing.T) {
	seen := map[string]bool{}
	for range 100 {
		key, hash, err := generate()
		if err != nil {
			t.Fatal(err)
		}
		if !keyFormat.MatchString(key) {
			t.Fatalf("key %q", key)
		}
		sum := sha256.Sum256([]byte(key))
		if hash != hex.EncodeToString(sum[:]) || Hash(key) != hash {
			t.Fatalf("hash of %q = %q", key, hash)
		}
		if seen[key] {
			t.Fatal("repeated key")
		}
		seen[key] = true
	}
	if CacheKey("abc") != "apikey:abc" {
		t.Errorf("cache key = %q", CacheKey("abc"))
	}
}
