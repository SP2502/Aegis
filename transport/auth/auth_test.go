package auth

import "testing"

func TestAuthorizationBoundaries(t *testing.T) {
	cases := []struct {
		p           Principal
		read, write bool
	}{{Principal{}, false, false}, {Principal{Authenticated: true, ID: "u", Interactive: true}, true, false}, {Principal{Authenticated: true, ID: "u", Interactive: true, Administrator: true}, true, false}, {Principal{Authenticated: true, ID: "u", Interactive: true, Elevated: true}, true, false}, {Principal{Authenticated: true, ID: "a", Interactive: true, Administrator: true, Elevated: true}, true, true}, {Principal{Authenticated: true, ID: "svc", Service: true, Administrator: true, Elevated: true}, true, false}}
	for _, v := range cases {
		if (Authorize(v.p, Read) == nil) != v.read || (Authorize(v.p, Administrative) == nil) != v.write {
			t.Fatal(v)
		}
	}
}
