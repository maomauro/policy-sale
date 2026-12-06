// Package crypto protege la placa y el documento (ADR-0007): cifrado a nivel de
// campo con AES-256-GCM, huella con clave (HMAC-SHA256) para buscar y máscara
// para mostrar.
package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const keySize = 32

// Contextos que se autentican junto con el dato cifrado (datos asociados de
// AES-GCM): un valor cifrado para una columna no se puede copiar a otra.
const (
	ContextPlate    = "orders.plate_encrypted"
	ContextDocument = "orders.document_encrypted"
)

// ParseKey decodifica una clave de 32 bytes en base64 (openssl rand -base64 32).
func ParseKey(b64 string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return nil, fmt.Errorf("crypto: la clave no es base64 válido: %w", err)
	}
	if len(key) != keySize {
		return nil, fmt.Errorf("crypto: la clave debe tener %d bytes y tiene %d", keySize, len(key))
	}
	return key, nil
}

// Protected es un dato ya protegido: cifrado, con su huella de búsqueda y,
// para la placa, la máscara que se puede mostrar.
type Protected struct {
	Encrypted []byte
	Hash      string
	Masked    string
}

// Protector cifra, firma y enmascara los datos personales.
type Protector struct {
	aead    cipher.AEAD
	hashKey []byte
}

// NewProtector crea el protector con dos claves distintas de 32 bytes: una para
// cifrar y otra para las huellas de búsqueda.
func NewProtector(encryptionKey, hashKey []byte) (*Protector, error) {
	if len(encryptionKey) != keySize || len(hashKey) != keySize {
		return nil, fmt.Errorf("crypto: las dos claves deben tener %d bytes", keySize)
	}
	if bytes.Equal(encryptionKey, hashKey) {
		return nil, errors.New("crypto: la clave de cifrado y la de huellas deben ser distintas")
	}
	block, err := aes.NewCipher(encryptionKey)
	if err != nil {
		return nil, fmt.Errorf("crypto: crear el cifrador: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("crypto: crear GCM: %w", err)
	}
	return &Protector{aead: aead, hashKey: append([]byte(nil), hashKey...)}, nil
}

// Normalize deja el valor en su forma canónica: mayúsculas y sin espacios,
// guiones ni puntos. Así "abc-123" y "ABC 123" dan la misma huella.
func Normalize(value string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '-', '.', '\t':
			return -1
		}
		return r
	}, strings.ToUpper(strings.TrimSpace(value)))
}

// MaskPlate deja visibles los últimos tres caracteres de la placa normalizada.
func MaskPlate(normalized string) string {
	runes := []rune(normalized)
	if len(runes) <= 3 {
		return strings.Repeat("*", len(runes))
	}
	return strings.Repeat("*", len(runes)-3) + string(runes[len(runes)-3:])
}

// Encrypt cifra con AES-256-GCM; el resultado lleva el nonce al inicio. context
// (la columna de destino) queda autenticado y debe repetirse al descifrar.
func (p *Protector) Encrypt(plain, context string) ([]byte, error) {
	nonce := make([]byte, p.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("crypto: generar el nonce: %w", err)
	}
	return p.aead.Seal(nonce, nonce, []byte(plain), []byte(context)), nil
}

// Decrypt descifra lo que produjo Encrypt y falla si el dato o su contexto cambiaron.
func (p *Protector) Decrypt(data []byte, context string) (string, error) {
	n := p.aead.NonceSize()
	if len(data) < n {
		return "", errors.New("crypto: dato cifrado demasiado corto")
	}
	plain, err := p.aead.Open(nil, data[:n], data[n:], []byte(context))
	if err != nil {
		return "", fmt.Errorf("crypto: descifrar: %w", err)
	}
	return string(plain), nil
}

// Hash calcula la huella con clave (HMAC-SHA256, en hexadecimal) del valor normalizado.
func (p *Protector) Hash(value string) string {
	mac := hmac.New(sha256.New, p.hashKey)
	mac.Write([]byte(Normalize(value)))
	return hex.EncodeToString(mac.Sum(nil))
}

// ProtectPlate cifra la placa normalizada y devuelve su huella y su máscara.
func (p *Protector) ProtectPlate(plate string) (Protected, error) {
	normalized := Normalize(plate)
	if normalized == "" {
		return Protected{}, errors.New("crypto: la placa está vacía")
	}
	enc, err := p.Encrypt(normalized, ContextPlate)
	if err != nil {
		return Protected{}, err
	}
	return Protected{Encrypted: enc, Hash: p.Hash(normalized), Masked: MaskPlate(normalized)}, nil
}

// ProtectDocument cifra el documento normalizado y devuelve su huella. No hay
// máscara: el documento no se muestra.
func (p *Protector) ProtectDocument(document string) (Protected, error) {
	normalized := Normalize(document)
	if normalized == "" {
		return Protected{}, errors.New("crypto: el documento está vacío")
	}
	enc, err := p.Encrypt(normalized, ContextDocument)
	if err != nil {
		return Protected{}, err
	}
	return Protected{Encrypted: enc, Hash: p.Hash(normalized)}, nil
}

// Fingerprint calcula una huella con clave (HMAC-SHA256, en hexadecimal) de varias
// partes ya normalizadas. Cada parte lleva su longitud, así ("ab","c") y ("a","bc")
// dan huellas distintas. Sirve para detectar si dos solicitudes son iguales sin
// guardar sus datos personales (ADR-0006).
func (p *Protector) Fingerprint(parts ...string) string {
	mac := hmac.New(sha256.New, p.hashKey)
	mac.Write([]byte("fingerprint-v1"))
	for _, part := range parts {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(part)))
		mac.Write(size[:])
		mac.Write([]byte(part))
	}
	return hex.EncodeToString(mac.Sum(nil))
}
