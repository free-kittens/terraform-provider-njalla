package provider

import "testing"

func TestNormalizeContent(t *testing.T) {
	tests := []struct {
		typ, in, want string
	}{
		{"MX", "mail.example.test.", "mail.example.test"},
		{"MX", "Mail.Example.TEST", "mail.example.test"},
		{"CNAME", "site.example.test.", "site.example.test"},
		{"SRV", "imap.example.test.", "imap.example.test"},
		{"TXT", `"v=spf1 include:spf.example.test -all"`, "v=spf1 include:spf.example.test -all"},
		{"TXT", "v=spf1 -all", "v=spf1 -all"},
		{"TXT", `"v=DKIM1; k=rsa; " "p=MIIB"`, "v=DKIM1; k=rsa; p=MIIB"},
		{"TXT", `"say \"hi\""`, `say "hi"`},
		{"TXT", `"unterminated`, `"unterminated`},
		{"TXT", `"a" b "c"`, `"a" b "c"`},
		{"TXT", `""`, ""},
		{"AAAA", "2001:0db8:0000:0000:0000:0000:0000:0001", "2001:db8::1"},
		{"A", " 192.0.2.1 ", "192.0.2.1"},
		{"A", "not-an-ip", "not-an-ip"},
		{"CAA", `0 issue "letsencrypt.org"`, `0 issue "letsencrypt.org"`},
	}
	for _, tt := range tests {
		if got := normalizeContent(tt.typ, tt.in); got != tt.want {
			t.Errorf("normalizeContent(%s, %q) = %q, want %q", tt.typ, tt.in, got, tt.want)
		}
	}
}

func TestNormalizeName(t *testing.T) {
	for in, want := range map[string]string{"": "@", "@": "@", "WWW": "www", "www.": "www", "_dmarc": "_dmarc"} {
		if got := normalizeName(in); got != want {
			t.Errorf("normalizeName(%q) = %q, want %q", in, got, want)
		}
	}
}
