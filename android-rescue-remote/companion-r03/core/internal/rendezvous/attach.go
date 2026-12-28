package rendezvous

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

// Attachment encryption for the R0.8 fallback. The key is derived from the
// pairing's mailbox key; the additional data binds the job and a label
// (file, offset or "listing"), so a chunk cannot be replayed into another
// file or position. The signed message carries SHA-256 of the ciphertext.

func (k Keys) fileAEAD() cipher.AEAD {
	key := derive(k.enc[:], nil, "arr-r08 attachment key v1", 32)
	b, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		panic(err)
	}
	return g
}

func fileAAD(job, label string) []byte { return []byte("arr-r08 file v1\x00" + job + "\x00" + label) }

// SealFile encrypts plaintext for job and label and returns the
// ciphertext with its hex SHA-256.
func SealFile(k Keys, job, label string, plain []byte) ([]byte, string, error) {
	if err := k.ready(); err != nil {
		return nil, "", err
	}
	g := k.fileAEAD()
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, "", err
	}
	ct := g.Seal(nonce, nonce, plain, fileAAD(job, label))
	sum := sha256.Sum256(ct)
	return ct, hex.EncodeToString(sum[:]), nil
}

// ErrFileAuth means an attachment failed its hash or decryption.
var ErrFileAuth = errors.New("rendezvous: attachment failed authentication")

// OpenFile checks the signed hash, then decrypts.
func OpenFile(k Keys, job, label, wantSHA string, ct []byte) ([]byte, error) {
	if err := k.ready(); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(ct)
	if hex.EncodeToString(sum[:]) != wantSHA {
		return nil, ErrFileAuth
	}
	g := k.fileAEAD()
	if len(ct) < g.NonceSize()+g.Overhead() {
		return nil, ErrFileAuth
	}
	pt, err := g.Open(nil, ct[:g.NonceSize()], ct[g.NonceSize():], fileAAD(job, label))
	if err != nil {
		return nil, ErrFileAuth
	}
	return pt, nil
}
