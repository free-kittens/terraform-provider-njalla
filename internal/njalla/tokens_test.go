package njalla_test

import (
	"context"
	"slices"
	"testing"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

func TestTokens_OnFake(t *testing.T) {
	ctx := context.Background()
	c := njallatest.NewServer(t, "secret", "a.test").Client()
	comment := "tfacc-1"
	tok, err := c.AddToken(ctx, njalla.TokenLimits{Comment: &comment, From: []string{"192.0.2.1"},
		Domains: []string{"a.test", "not-mine.test"}, Methods: []string{"get-domain", "no-such-method"}})
	if err != nil || len(tok.Key) != 40 {
		t.Fatalf("add: %v, key length %d", err, len(tok.Key))
	}
	// Unknown entries are dropped, as Njalla does.
	if !slices.Equal(tok.Domains, []string{"a.test"}) || !slices.Equal(tok.Methods, []string{"get-domain"}) {
		t.Errorf("stored domains %v, methods %v", tok.Domains, tok.Methods)
	}
	// Edit only changes what it's sent; an empty list removes the limit.
	got, err := c.EditToken(ctx, tok.Key, njalla.TokenLimits{Methods: []string{}})
	if err != nil || got.Methods != nil || !slices.Equal(got.Domains, []string{"a.test"}) {
		t.Fatalf("edit: %+v, %v", got, err)
	}
	if g, _ := c.GetToken(ctx, tok.Key); g == nil || g.Comment != "tfacc-1" {
		t.Fatalf("get = %+v", g)
	}
	if err := c.RemoveToken(ctx, tok.Key); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveToken(ctx, tok.Key); !njalla.IsNoSuchToken(err) {
		t.Fatalf("second remove: err = %v, want no such token", err)
	}
}
