// Package crx packs and reads CRX3 files, the signed zip Chromium installs
// extensions from. The header is a protobuf, encoded here by hand because
// it has three fields.
package crx

import (
	"archive/zip"
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const (
	magic        = "Cr24"
	signedPrefix = "CRX3 SignedData\x00"
	fieldProof   = 2     // CrxFileHeader.sha256_with_rsa
	fieldSigned  = 10000 // CrxFileHeader.signed_header_data
)

func appendVarint(b []byte, v uint64) []byte { return binary.AppendUvarint(b, v) }

func appendBytes(b []byte, field uint64, v []byte) []byte {
	b = appendVarint(b, field<<3|2)
	b = appendVarint(b, uint64(len(v)))
	return append(b, v...)
}

// field reads one length-delimited protobuf field.
func field(b []byte) (num uint64, val, rest []byte, err error) {
	tag, n := binary.Uvarint(b)
	if n <= 0 || tag&7 != 2 {
		return 0, nil, nil, errors.New("bad CRX header")
	}
	l, m := binary.Uvarint(b[n:])
	if m <= 0 || l > uint64(len(b)-n-m) {
		return 0, nil, nil, errors.New("bad CRX header")
	}
	s := n + m
	return tag >> 3, b[s : s+int(l)], b[s+int(l):], nil
}

func signedInput(signed, zipData []byte) []byte {
	in := append([]byte(signedPrefix), binary.LittleEndian.AppendUint32(nil, uint32(len(signed)))...)
	in = append(in, signed...)
	return append(in, zipData...)
}

// Pack signs zipData with key and returns the CRX3 file.
func Pack(zipData []byte, key *rsa.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(der)
	signed := appendBytes(nil, 1, sum[:16])
	h := sha256.Sum256(signedInput(signed, zipData))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, h[:])
	if err != nil {
		return nil, err
	}
	proof := appendBytes(appendBytes(nil, 1, der), 2, sig)
	header := appendBytes(appendBytes(nil, fieldProof, proof), fieldSigned, signed)
	out := append([]byte(magic), binary.LittleEndian.AppendUint32(nil, 3)...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(header)))
	out = append(out, header...)
	return append(out, zipData...), nil
}

// Parse checks the magic, the version and the signature, and returns the
// extension ID of the signing key and the zip.
func Parse(crx []byte) (id string, zipData []byte, err error) {
	if len(crx) < 12 || string(crx[:4]) != magic {
		return "", nil, errors.New("not a CRX file")
	}
	if v := binary.LittleEndian.Uint32(crx[4:]); v != 3 {
		return "", nil, fmt.Errorf("CRX version %d is not supported", v)
	}
	hl := uint64(binary.LittleEndian.Uint32(crx[8:]))
	if hl > uint64(len(crx)-12) {
		return "", nil, errors.New("bad CRX header length")
	}
	header, zipData := crx[12:12+hl], crx[12+hl:]
	var proof, signed []byte
	for len(header) > 0 {
		var num uint64
		var val []byte
		if num, val, header, err = field(header); err != nil {
			return "", nil, err
		}
		switch num {
		case fieldProof:
			if proof == nil {
				proof = val
			}
		case fieldSigned:
			signed = val
		}
	}
	var der, sig []byte
	for len(proof) > 0 {
		var num uint64
		var val []byte
		if num, val, proof, err = field(proof); err != nil {
			return "", nil, err
		}
		switch num {
		case 1:
			der = val
		case 2:
			sig = val
		}
	}
	if der == nil || sig == nil || signed == nil {
		return "", nil, errors.New("CRX has no signature")
	}
	pub, err := x509.ParsePKIXPublicKey(der)
	rk, ok := pub.(*rsa.PublicKey)
	if err != nil || !ok {
		return "", nil, errors.New("CRX key is not an RSA public key")
	}
	h := sha256.Sum256(signedInput(signed, zipData))
	if err := rsa.VerifyPKCS1v15(rk, crypto.SHA256, h[:], sig); err != nil {
		return "", nil, errors.New("CRX signature does not match its contents")
	}
	id = IDFromKey(der)
	if num, v, _, err := field(signed); err != nil || num != 1 || !sameID(v, der) {
		return "", nil, errors.New("CRX id does not match its key")
	}
	return id, zipData, nil
}

func sameID(crxID, der []byte) bool {
	sum := sha256.Sum256(der)
	return bytes.Equal(crxID, sum[:16])
}

// Manifest returns the version in the extension's manifest.json.
func Manifest(crx []byte) (version string, err error) {
	_, z, err := Parse(crx)
	if err != nil {
		return "", err
	}
	zr, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		return "", err
	}
	f, err := zr.Open("manifest.json")
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return "", err
	}
	var m struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &m); err != nil || m.Version == "" {
		return "", errors.New("manifest.json has no version")
	}
	return m.Version, nil
}

// IDFromKey maps the first 16 bytes of sha256(der) to the letters a..p, one
// per nibble, which is how Chromium names an extension.
func IDFromKey(der []byte) string {
	sum := sha256.Sum256(der)
	id := make([]byte, 32)
	for i, b := range sum[:16] {
		id[2*i] = 'a' + b>>4
		id[2*i+1] = 'a' + b&0xf
	}
	return string(id)
}
