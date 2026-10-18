package apikeys

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
)

const keyPrefix = "gw_"

// generate makes a key of RN-12: gw_ + 64 hex of 32 bytes of crypto/rand, plus the hash to store.
func generate() (key, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	key = keyPrefix + hex.EncodeToString(b)
	return key, Hash(key), nil
}

// Hash is the SHA-256 hex stored in key_hash; 256 bits of entropy need no slow hash (03-arquitectura §9).
func Hash(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// CacheKey is the Redis entry of a key, by hash (CA-09.3).
func CacheKey(hash string) string { return "apikey:" + hash }
