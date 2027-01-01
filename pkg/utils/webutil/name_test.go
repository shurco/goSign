package webutil

import "testing"

func TestUnsafeName(t *testing.T) {
	for name, want := range map[string]bool{
		"Acme": false, "شرکت\u200cها": false, "क्\u200dष": false,
		"a\nb": true, "Acme \u202etxt.exe": true, "a\u2066b": true, "a\u200fb": true,
	} {
		if got := UnsafeName(name); got != want {
			t.Errorf("%q: %t, want %t", name, got, want)
		}
	}
}

func TestValidate_PlainName(t *testing.T) {
	type named struct {
		Name string `validate:"plain_name"`
	}
	if err := ValidateStruct(named{"Acme"}); err != nil {
		t.Errorf("a plain name: %v", err)
	}
	if err := ValidateStruct(named{"Acme \u202etxt"}); err == nil {
		t.Error("a name that turns the text around is taken")
	}
}
