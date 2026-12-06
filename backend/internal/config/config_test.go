package config

import "testing"

func TestLoadTrustedProxies(t *testing.T) {
	cases := []struct {
		value string
		want  []string // nil with ok=false means Load must fail
		ok    bool
	}{
		{"", nil, true},
		{"10.0.0.2", []string{"10.0.0.2/32"}, true},
		{" 10.0.0.2 , 192.168.5.0/24,fd00::/64 ", []string{"10.0.0.2/32", "192.168.5.0/24", "fd00::/64"}, true},
		{"::1", []string{"::1/128"}, true},
		{"proxy.local", nil, false},
		{"10.0.0.2/33", nil, false},
		{"0.0.0.0/0", nil, false},
		{"::/0", nil, false},
		{"10.0.0.5/8", nil, false},
		{"::ffff:10.0.0.2", nil, false},
		{"fe80::1%en0", nil, false},
	}
	for _, c := range cases {
		t.Run(c.value, func(t *testing.T) {
			t.Setenv("APP_ENV", "development")
			t.Setenv("PORT", "")
			t.Setenv("TOKEN_TTL", "")
			t.Setenv("ALLOW_DEMO_DATA", "")
			t.Setenv("TRUSTED_PROXIES", c.value)

			cfg, err := Load()
			if (err == nil) != c.ok {
				t.Fatalf("Load() error = %v, want ok=%v", err, c.ok)
			}
			if !c.ok {
				return
			}
			if len(cfg.TrustedProxies) != len(c.want) {
				t.Fatalf("proxies = %v, want %v", cfg.TrustedProxies, c.want)
			}
			for i, want := range c.want {
				if got := cfg.TrustedProxies[i].String(); got != want {
					t.Errorf("proxy %d = %s, want %s", i, got, want)
				}
			}
		})
	}
}
