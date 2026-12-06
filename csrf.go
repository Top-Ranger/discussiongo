// SPDX-License-Identifier: Apache-2.0
// Copyright 2024 Marcus Soll
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	  http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"sync"
	"time"
)

// csrfLoginPrincipal is the principal used for the login form token, where no user exists yet.
const csrfLoginPrincipal = "login form"

const (
	csrfNonceSize  = 16
	csrfExpirySize = 8
	csrfMACSize    = sha256.Size
	csrfTokenSize  = csrfNonceSize + csrfExpirySize + csrfMACSize
)

var (
	csrfSecret        = []byte{}
	csrfSecretInit    = sync.Once{}
	csrfSecretInitErr error
	csrfTokenEncoding = base64.RawURLEncoding
)

func initCSRFSecret() {
	csrfSecretInit.Do(func() {
		b := make([]byte, 32)
		_, csrfSecretInitErr = rand.Read(b)
		if csrfSecretInitErr == nil {
			csrfSecret = b
		}
	})
}

// csrfMAC computes the keyed hash binding a token to a principal, a per-page nonce and an expiry.
func csrfMAC(principal string, nonce []byte, expiry time.Time) []byte {
	initCSRFSecret()
	h := hmac.New(sha256.New, csrfSecret)
	h.Write([]byte(principal))
	h.Write([]byte{0})
	h.Write(nonce)
	var exp [csrfExpirySize]byte
	binary.BigEndian.PutUint64(exp[:], uint64(expiry.Unix()))
	h.Write(exp[:])
	return h.Sum(nil)
}

// newCSRFToken issues a fresh stateless CSRF token for a principal (usually the logged in user).
// Every call returns a unique token ("one per page"), bound to the principal and expiring after
// the configured token duration. No server side state is kept.
func newCSRFToken(principal string) (string, error) {
	return newCSRFTokenWithTTL(principal, csrfTokenDuration)
}

func newCSRFTokenWithTTL(principal string, ttl time.Duration) (string, error) {
	initCSRFSecret()
	if csrfSecretInitErr != nil {
		return "", csrfSecretInitErr
	}

	nonce := make([]byte, csrfNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}

	expiry := time.Now().Add(ttl)
	mac := csrfMAC(principal, nonce, expiry)

	token := make([]byte, 0, csrfTokenSize)
	token = append(token, nonce...)
	var exp [csrfExpirySize]byte
	binary.BigEndian.PutUint64(exp[:], uint64(expiry.Unix()))
	token = append(token, exp[:]...)
	token = append(token, mac...)
	return csrfTokenEncoding.EncodeToString(token), nil
}

// verifyCSRFToken checks that a token was issued for the given principal and has not expired.
func verifyCSRFToken(principal, token string) bool {
	initCSRFSecret()
	if csrfSecretInitErr != nil {
		return false
	}

	raw, err := csrfTokenEncoding.DecodeString(token)
	if err != nil || len(raw) != csrfTokenSize {
		return false
	}

	nonce := raw[:csrfNonceSize]
	var exp [csrfExpirySize]byte
	copy(exp[:], raw[csrfNonceSize:csrfNonceSize+csrfExpirySize])
	expiry := time.Unix(int64(binary.BigEndian.Uint64(exp[:])), 0)
	mac := raw[csrfNonceSize+csrfExpirySize:]

	if time.Now().After(expiry) {
		return false
	}

	expected := csrfMAC(principal, nonce, expiry)
	return subtle.ConstantTimeCompare(expected, mac) == 1
}
