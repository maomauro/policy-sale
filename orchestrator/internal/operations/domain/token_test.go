package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var (
	secret = strings.Repeat("k", 32)
	base   = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
)

func newSigner(t *testing.T, s string) *TokenSigner {
	t.Helper()
	signer, err := NewTokenSigner(s)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func TestToken_EmiteYVerifica(t *testing.T) {
	s := newSigner(t, secret)
	token := s.Issue(Claims{OperatorID: "op-1", Username: "ana", ExpiresAt: base.Add(time.Hour)})
	got, err := s.Verify(token, base)
	if err != nil {
		t.Fatal(err)
	}
	if got.OperatorID != "op-1" || got.Username != "ana" || !got.ExpiresAt.Equal(base.Add(time.Hour)) {
		t.Fatalf("claims inesperadas: %+v", got)
	}
}

func TestToken_VenceEnElInstanteDelVencimiento(t *testing.T) {
	s := newSigner(t, secret)
	token := s.Issue(Claims{OperatorID: "op-1", Username: "ana", ExpiresAt: base.Add(time.Hour)})
	if _, err := s.Verify(token, base.Add(time.Hour-time.Second)); err != nil {
		t.Fatalf("un segundo antes todavía vale: %v", err)
	}
	if _, err := s.Verify(token, base.Add(time.Hour)); !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("al vencer debe dar ErrExpiredToken, dio %v", err)
	}
}

func TestToken_RechazaLoAlteradoOFirmadoConOtroSecreto(t *testing.T) {
	s := newSigner(t, secret)
	token := s.Issue(Claims{OperatorID: "op-1", Username: "ana", ExpiresAt: base.Add(time.Hour)})
	parts := strings.Split(token, ".")

	otherPayload := newSigner(t, secret).Issue(Claims{OperatorID: "op-2", Username: "luis", ExpiresAt: base.Add(time.Hour)})
	forged := parts[0] + "." + strings.Split(otherPayload, ".")[1] + "." + parts[2] // payload ajeno, firma original

	for name, tk := range map[string]string{
		"vacío":                "",
		"sin partes":           "abc",
		"versión distinta":     "v2." + parts[1] + "." + parts[2],
		"firma alterada":       parts[0] + "." + parts[1] + "." + parts[2][:len(parts[2])-2] + "xx",
		"payload ajeno":        forged,
		"firma que no es b64":  parts[0] + "." + parts[1] + ".***",
		"otro secreto":         newSigner(t, strings.Repeat("z", 32)).Issue(Claims{OperatorID: "op-1", Username: "ana", ExpiresAt: base.Add(time.Hour)}),
		"cuatro partes":        token + ".x",
		"payload sin operador": newSigner(t, secret).Issue(Claims{ExpiresAt: base.Add(time.Hour)}),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := s.Verify(tk, base); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("debe dar ErrInvalidToken, dio %v", err)
			}
		})
	}
}

func TestToken_ElSecretoDebeTenerAlMenos32Caracteres(t *testing.T) {
	if _, err := NewTokenSigner(strings.Repeat("a", 31)); err == nil {
		t.Fatal("31 caracteres no deben alcanzar")
	}
	if _, err := NewTokenSigner(strings.Repeat("a", 32)); err != nil {
		t.Fatalf("32 caracteres sí: %v", err)
	}
}
