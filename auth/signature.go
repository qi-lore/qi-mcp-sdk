package auth

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"math/big"
	"strings"
)

func verifySignature(alg string, key crypto.PublicKey, signingInput, signature []byte) error {
	switch alg {
	case "RS256", "RS384", "RS512":
		pub, ok := key.(*rsa.PublicKey)
		if !ok {
			return fmt.Errorf("auth: key is not RSA")
		}
		hash, digest := hashDigest(alg, signingInput)
		return rsa.VerifyPKCS1v15(pub, hash, digest, signature)

	case "PS256", "PS384", "PS512":
		pub, ok := key.(*rsa.PublicKey)
		if !ok {
			return fmt.Errorf("auth: key is not RSA")
		}
		hash, digest := hashDigest(alg, signingInput)
		return rsa.VerifyPSS(pub, hash, digest, signature, &rsa.PSSOptions{
			SaltLength: rsa.PSSSaltLengthEqualsHash,
			Hash:       hash,
		})

	case "ES256", "ES384", "ES512":
		pub, ok := key.(*ecdsa.PublicKey)
		if !ok {
			return fmt.Errorf("auth: key is not ECDSA")
		}
		_, digest := hashDigest(alg, signingInput)
		size := (pub.Curve.Params().BitSize + 7) / 8
		if len(signature) != 2*size {
			return fmt.Errorf("auth: invalid ECDSA signature length")
		}
		r := new(big.Int).SetBytes(signature[:size])
		s := new(big.Int).SetBytes(signature[size:])
		if !ecdsa.Verify(pub, digest, r, s) {
			return fmt.Errorf("auth: invalid ECDSA signature")
		}
		return nil

	case "EdDSA":
		pub, ok := key.(ed25519.PublicKey)
		if !ok {
			return fmt.Errorf("auth: key is not Ed25519")
		}
		if !ed25519.Verify(pub, signingInput, signature) {
			return fmt.Errorf("auth: invalid EdDSA signature")
		}
		return nil

	default:
		return fmt.Errorf("auth: unsupported algorithm %q", alg)
	}
}

func hashDigest(alg string, data []byte) (crypto.Hash, []byte) {
	switch {
	case strings.HasSuffix(alg, "256"):
		h := sha256.Sum256(data)
		return crypto.SHA256, h[:]
	case strings.HasSuffix(alg, "384"):
		h := sha512.Sum384(data)
		return crypto.SHA384, h[:]
	case strings.HasSuffix(alg, "512"):
		h := sha512.Sum512(data)
		return crypto.SHA512, h[:]
	default:
		return 0, nil
	}
}
