package password

import "testing"

func TestIsCommon(t *testing.T) {
	for p, want := range map[string]bool{
		"password": true, "PassWord": true, "12345678": true, "iloveyou": true,
		"SecureP@ss1": false, "BrandNewP@ss1": false, "correct horse battery": false, "": false,
	} {
		if IsCommon(p) != want {
			t.Errorf("IsCommon(%q) = %t, want %t", p, !want, want)
		}
	}
}
