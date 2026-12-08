package authorname

import "testing"

// Cases is shared with the SQL parity test in internal/db.
var Cases = []struct{ In, Form, Key string }{
	{"Campbell, Jack", "Jack Campbell", "jack campbell"},
	{"Jack Campbell", "Jack Campbell", "jack campbell"},
	{"  jack   campbell ", "jack campbell", "jack campbell"},
	{"Le Guin, Ursula K.", "Ursula K. Le Guin", "ursula k le guin"},
	{"King, Martin Luther, Jr.", "Martin Luther King Jr.", "martin luther king jr"},
	{"Martin Luther King, Jr.", "Martin Luther King, Jr.", "martin luther king jr"},
	{"J.R.R. Tolkien", "J.R.R. Tolkien", "j r r tolkien"},
	{"J. R. R. Tolkien", "J. R. R. Tolkien", "j r r tolkien"},
	{"Tolkien, J. R. R.", "J. R. R. Tolkien", "j r r tolkien"},
	{"Plato", "Plato", "plato"},
	{"Smith,", "Smith,", "smith"},
	{"a, b, c", "a, b, c", "a b c"},
	{"Brontë, Charlotte", "Charlotte Brontë", "charlotte brontë"},
}

func TestFormAndKey(t *testing.T) {
	for _, c := range Cases {
		if got := Form(c.In); got != c.Form {
			t.Errorf("Form(%q) = %q, want %q", c.In, got, c.Form)
		}
		if got := Key(c.In); got != c.Key {
			t.Errorf("Key(%q) = %q, want %q", c.In, got, c.Key)
		}
	}
}

func TestSimilar(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"Jack Campbell", "J. Campbell", true},
		{"J.R.R. Tolkien", "JRR Tolkien", true},
		{"Charlotte Bronte", "Charlotte Brontë", true},
		{"Ursula K. Le Guin", "Ursula Le Guin", true},
		{"Brandon Sanderson", "Brandon Sandersen", true},
		{"Jack Campbell", "John Campbell", false},
		{"John Smith", "Joan Smith", false},
		{"Jack Campbell", "Jack Campbell", false},
		{"Plato", "Plutarch", false},
		{"Stephen King", "Stephen Kong", true},
		{"Mary Shelley", "Percy Shelley", false},
	} {
		if got := Similar(Key(c.a), Key(c.b)); got != c.want {
			t.Errorf("Similar(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
