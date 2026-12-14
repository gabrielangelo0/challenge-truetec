// Package infra tem utilitários sem dependência externa.
package infra

import (
	"crypto/rand"
	"fmt"
)

// NewUUID gera um UUID v4 usando só a biblioteca padrão.
func NewUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand só falha se o sistema estiver com problema sério
		panic(fmt.Sprintf("crypto/rand: %v", err))
	}
	b[6] = (b[6] & 0x0f) | 0x40 // versão 4
	b[8] = (b[8] & 0x3f) | 0x80 // variante RFC 4122
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
