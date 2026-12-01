package server

import (
	"encoding/base64"
	"testing"

	"github.com/gnolang/gno/tm2/pkg/crypto/secp256k1"
)

func TestVerifyArbitraryWalletSignature(t *testing.T) {
	key := secp256k1.GenPrivKey()
	pub := key.PubKey().(secp256k1.PubKeySecp256k1)
	account := pub.Address().String()
	if !validAddress(account) || validAddress("g1wrong") {
		t.Fatal("address validation failed")
	}
	message := "Sign in to Realm\nNonce: a-check"
	sig, err := key.Sign(signBytes("dev", account, message))
	if err != nil {
		t.Fatal(err)
	}
	publicKey := base64.StdEncoding.EncodeToString(pub[:])
	proof := base64.StdEncoding.EncodeToString(sig)
	if !verifySignature("dev", account, message, publicKey, proof) ||
		verifySignature("other", account, message, publicKey, proof) ||
		verifySignature("dev", account, message+"!", publicKey, proof) {
		t.Fatal("signatures must be bound to the expected challenge and chain")
	}
}
