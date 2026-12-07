package client

import (
	"errors"
	"fmt"
	"testing"
)

func TestFixedIPHolder(t *testing.T) {
	inUse := &Error{StatusCode: 400, Code: "error", Message: "api.err.FixedIpAlreadyUsedByClient", Body: `{"meta":{"rc":"error","mac":"02:00:00:00:00:0a","msg":"api.err.FixedIpAlreadyUsedByClient"},"data":[]}`}
	for _, tc := range []struct {
		name       string
		err        error
		wantHolder string
		wantOK     bool
	}{
		{"names the client from meta.mac, also when wrapped", fmt.Errorf("put: %w", inUse), "02:00:00:00:00:0a", true},
		{"no mac in the body", &Error{StatusCode: 400, Message: "api.err.FixedIpAlreadyUsedByClient", Body: `{"meta":{"rc":"error"}}`}, "another client", true},
		{"another controller error", &Error{StatusCode: 400, Message: "api.err.InvalidFixedIP"}, "", false},
		{"not an API error", errors.New("connection refused"), "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			holder, ok := fixedIPHolder(tc.err)
			if holder != tc.wantHolder || ok != tc.wantOK {
				t.Fatalf("fixedIPHolder = %q, %v; want %q, %v", holder, ok, tc.wantHolder, tc.wantOK)
			}
		})
	}
}
