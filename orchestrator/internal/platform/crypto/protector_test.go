package crypto

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func newTestProtector(t *testing.T) *Protector {
	t.Helper()
	p, err := NewProtector(bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestEncrypt_IdaYVuelta(t *testing.T) {
	p := newTestProtector(t)
	enc, err := p.Encrypt("ABC123", ContextPlate)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(enc, []byte("ABC123")) {
		t.Fatal("el dato cifrado no debe contener el valor en claro")
	}
	got, err := p.Decrypt(enc, ContextPlate)
	if err != nil || got != "ABC123" {
		t.Fatalf("Decrypt = %q, %v", got, err)
	}
}

func TestEncrypt_CadaCifradoUsaOtroNonce(t *testing.T) {
	p := newTestProtector(t)
	a, _ := p.Encrypt("ABC123", ContextPlate)
	b, _ := p.Encrypt("ABC123", ContextPlate)
	if bytes.Equal(a, b) {
		t.Fatal("dos cifrados del mismo valor no deben ser iguales")
	}
}

func TestDecrypt_DetectaAlteraciones(t *testing.T) {
	p := newTestProtector(t)
	enc, _ := p.Encrypt("ABC123", ContextPlate)
	enc[len(enc)-1] ^= 0xff
	if _, err := p.Decrypt(enc, ContextPlate); err == nil {
		t.Fatal("se esperaba error con el dato alterado")
	}
	if _, err := p.Decrypt([]byte{1, 2}, ContextPlate); err == nil {
		t.Fatal("se esperaba error con un dato demasiado corto")
	}
}

func TestHash_NormalizaYDependeDeLaClave(t *testing.T) {
	p := newTestProtector(t)
	if p.Hash("abc-123") != p.Hash(" ABC 123 ") {
		t.Fatal("la huella debe ignorar mayúsculas, espacios y guiones")
	}
	if p.Hash("ABC123") == p.Hash("ABC124") {
		t.Fatal("valores distintos deben dar huellas distintas")
	}
	otra, _ := NewProtector(bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{3}, 32))
	if p.Hash("ABC123") == otra.Hash("ABC123") {
		t.Fatal("con otra clave la huella debe cambiar")
	}
}

func TestProtectPlate_DevuelveCifradoHuellaYMascara(t *testing.T) {
	p := newTestProtector(t)
	got, err := p.ProtectPlate("abc-123")
	if err != nil {
		t.Fatal(err)
	}
	if got.Masked != "***123" || got.Hash != p.Hash("ABC123") || len(got.Encrypted) == 0 {
		t.Fatalf("resultado inesperado: %+v", got)
	}
	plain, _ := p.Decrypt(got.Encrypted, ContextPlate)
	if plain != "ABC123" {
		t.Fatalf("se guarda la placa normalizada, llegó %q", plain)
	}
}

func TestProtectDocument_SinMascara(t *testing.T) {
	p := newTestProtector(t)
	got, err := p.ProtectDocument("1.020.304.050")
	if err != nil {
		t.Fatal(err)
	}
	if got.Masked != "" || got.Hash != p.Hash("1020304050") {
		t.Fatalf("resultado inesperado: %+v", got)
	}
}

func TestProtect_RechazaValoresVacios(t *testing.T) {
	p := newTestProtector(t)
	if _, err := p.ProtectPlate("  - "); err == nil {
		t.Fatal("se esperaba error con la placa vacía")
	}
	if _, err := p.ProtectDocument(""); err == nil {
		t.Fatal("se esperaba error con el documento vacío")
	}
}

func TestMaskPlate(t *testing.T) {
	casos := map[string]string{"ABC123": "***123", "AB": "**", "ABCD": "*BCD", "": ""}
	for in, want := range casos {
		if got := MaskPlate(in); got != want {
			t.Errorf("MaskPlate(%q) = %q, se esperaba %q", in, got, want)
		}
	}
}

func TestNewProtector_ValidaLasClaves(t *testing.T) {
	buena := bytes.Repeat([]byte{1}, 32)
	if _, err := NewProtector(buena[:16], buena); err == nil {
		t.Fatal("se esperaba error con una clave corta")
	}
	if _, err := NewProtector(buena, buena); err == nil {
		t.Fatal("se esperaba error con las dos claves iguales")
	}
}

func TestParseKey(t *testing.T) {
	ok := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	if _, err := ParseKey(ok + "\n"); err != nil {
		t.Fatalf("clave válida rechazada: %v", err)
	}
	corta := base64.StdEncoding.EncodeToString([]byte("corta"))
	for _, malo := range []string{"", "no es base64!", corta, strings.Repeat("A", 10)} {
		if _, err := ParseKey(malo); err == nil {
			t.Errorf("ParseKey(%q) debía fallar", malo)
		}
	}
}

func TestDecrypt_ExigeElMismoContexto(t *testing.T) {
	p := newTestProtector(t)
	enc, _ := p.Encrypt("ABC123", ContextPlate)
	if _, err := p.Decrypt(enc, ContextDocument); err == nil {
		t.Fatal("un valor cifrado para la placa no debe descifrarse como documento")
	}
}

func TestFingerprint_DependeDeLasPartesYDeLaClave(t *testing.T) {
	p := newTestProtector(t)
	a := p.Fingerprint("ABC123", "1020304050", "2020")
	if a != p.Fingerprint("ABC123", "1020304050", "2020") {
		t.Fatal("la misma entrada debe dar la misma huella")
	}
	if a == p.Fingerprint("ABC123", "1020304050", "2021") {
		t.Fatal("otra parte debe dar otra huella")
	}
	if p.Fingerprint("ab", "c") == p.Fingerprint("a", "bc") {
		t.Fatal("los límites entre partes deben contar")
	}
	other, err := NewProtector(bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatal(err)
	}
	if a == other.Fingerprint("ABC123", "1020304050", "2020") {
		t.Fatal("otra clave debe dar otra huella")
	}
}
