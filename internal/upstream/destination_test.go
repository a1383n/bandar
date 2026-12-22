package upstream

import "testing"

func TestDialPolicy(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "::1", "::ffff:127.0.0.1", "169.254.1.1", "10.0.0.1", "100.64.0.1", "fc00::1", "fe80::1"} {
		if _, err := permittedIPs(t.Context(), host, false); err == nil {
			t.Errorf("unexpected public destination %s", host)
		}
	}
	if _, err := permittedIPs(t.Context(), "127.0.0.1", true); err != nil {
		t.Fatal(err)
	}
}
