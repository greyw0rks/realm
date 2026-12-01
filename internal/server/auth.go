package server

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gnolang/gno/tm2/pkg/crypto"
	"github.com/gnolang/gno/tm2/pkg/crypto/secp256k1"
	"github.com/jackc/pgx/v5"
	"github.com/greyw0rks/realm/internal/guard"
)

const sessionCookie = "realm_session"
const sessionDuration = 12 * time.Hour

func validAddress(address string) bool {
	if !strings.HasPrefix(address, "g1") || len(address) != 40 {
		return false
	}
	parsed, err := crypto.AddressFromBech32(address)
	return err == nil && parsed.String() == address
}

func (s *Server) message(address, nonce string) string {
	return fmt.Sprintf("Sign in to Realm\nOrigin: %s\nNetwork: %s\nAddress: %s\nNonce: %s", s.origin, s.Config.ChainID, address, nonce)
}

func signBytes(chainID, address, message string) []byte {
	data, _ := json.Marshal(map[string]any{
		"account_number": "0", "chain_id": chainID, "fee": map[string]any{"amount": []any{}, "gas": "0"},
		"memo": "", "msgs": []any{map[string]any{
			"type": "sign/MsgSignData", "value": map[string]string{"data": base64.StdEncoding.EncodeToString([]byte(message)), "signer": address},
		}},
		"sequence": "0",
	})
	return data
}

func verifySignature(chainID, address, message, encodedKey, encodedSignature string) bool {
	key, err := base64.StdEncoding.DecodeString(encodedKey)
	if err != nil || len(key) != secp256k1.PubKeySecp256k1Size {
		return false
	}
	signature, err := base64.StdEncoding.DecodeString(encodedSignature)
	if err != nil || len(signature) != 64 {
		return false
	}
	var publicKey secp256k1.PubKeySecp256k1
	copy(publicKey[:], key)
	return publicKey.Address().String() == address && publicKey.VerifyBytes(signBytes(chainID, address, message), signature)
}

func (s *Server) challenge(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Address string `json:"address"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if !validAddress(input.Address) {
		fail(w, http.StatusBadRequest, "provide a valid Gno wallet address")
		return
	}
	nonce, err := s.store.mintChallenge(r.Context(), input.Address)
	if err != nil {
		if errors.Is(err, errChallengeLimit) {
			fail(w, http.StatusTooManyRequests, err.Error())
		} else {
			s.internal(w, err)
		}
		return
	}
	writeJSON(w, map[string]string{"nonce": nonce, "message": s.message(input.Address, nonce)})
}

func (s *Server) createSession(w http.ResponseWriter, r *http.Request) {
	var input struct{ Nonce, PublicKey, Signature string }
	if !readJSON(w, r, &input) {
		return
	}
	if !digestPattern.MatchString(input.Nonce) {
		fail(w, http.StatusBadRequest, "invalid wallet nonce")
		return
	}
	address, err := s.store.challenge(r.Context(), input.Nonce)
	if err == pgx.ErrNoRows || (err == nil && !verifySignature(s.Config.ChainID, address, s.message(address, input.Nonce), input.PublicKey, input.Signature)) {
		fail(w, http.StatusUnauthorized, "challenge has expired, was used, or the wallet signature is invalid")
		return
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	token, err := s.store.startSession(r.Context(), input.Nonce, address)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusUnauthorized, "wallet challenge has already been consumed")
		return
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	s.cookie(w, token, int(sessionDuration.Seconds()))
	writeJSON(w, map[string]string{"address": address})
}

func (s *Server) cookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/api", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: strings.HasPrefix(s.origin, "https://")})
}

func (s *Server) signOut(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		if _, err := s.store.Exec(r.Context(), `DELETE FROM realm_sessions WHERE token_hash=$1`, guard.Digest([]byte(cookie.Value))); err != nil {
			s.internal(w, err)
			return
		}
	}
	s.cookie(w, "", -1)
	writeJSON(w, map[string]bool{"signedOut": true})
}

func (s *Server) actor(w http.ResponseWriter, r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	var address string
	if err == nil && digestPattern.MatchString(cookie.Value) {
		err = s.store.QueryRow(r.Context(), `SELECT address FROM realm_sessions WHERE token_hash=$1 AND expires_at > now()`,
			guard.Digest([]byte(cookie.Value))).Scan(&address)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			s.internal(w, err)
			return ""
		}
	}
	if address == "" {
		fail(w, http.StatusUnauthorized, "connect your Gno wallet first")
	}
	return address
}
