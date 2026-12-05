package config

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestDefaultsAndRequiredDatabase(t *testing.T) {
	_, err := loadFrom(env(nil))
	if err == nil || !strings.Contains(err.Error(), "LITARA_DATABASE_URL is required") {
		t.Fatalf("want actionable missing-url error, got %v", err)
	}
	c, err := loadFrom(env(map[string]string{"LITARA_DATABASE_URL": "postgres://u:secret@h/db"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.InspectWorkers != 2 || c.InspectTimeout != time.Minute || c.HTTPAddr != "127.0.0.1:8080" {
		t.Fatalf("%+v", c)
	}
}

func TestAllErrorsReportedAndNoSecretLeak(t *testing.T) {
	_, err := loadFrom(env(map[string]string{
		"LITARA_DATABASE_URL":       "mysql://u:hunter2@h/db",
		"LITARA_INSPECT_WORKERS":    "many",
		"LITARA_INSPECT_TIMEOUT":    "soon",
		"LITARA_LOG_LEVEL":          "loud",
		"LITARA_RESCUE_STUCK_AFTER": "1s",
	}))
	if err == nil {
		t.Fatal("expected errors")
	}
	msg := err.Error()
	for _, want := range []string{"DATABASE_URL must be a postgres", "INSPECT_WORKERS must be an integer", "INSPECT_TIMEOUT must be a duration", "LOG_LEVEL"} {
		if !strings.Contains(msg, want) {
			t.Errorf("missing %q in:\n%s", want, msg)
		}
	}
	if strings.Contains(msg, "hunter2") {
		t.Fatal("error leaks the database password")
	}
}

func TestRescueMustExceedTimeout(t *testing.T) {
	_, err := loadFrom(env(map[string]string{
		"LITARA_DATABASE_URL": "postgres://h/db", "LITARA_INSPECT_TIMEOUT": "10m", "LITARA_RESCUE_STUCK_AFTER": "5m",
	}))
	if err == nil || !strings.Contains(err.Error(), "RESCUE_STUCK_AFTER") {
		t.Fatalf("got %v", err)
	}
}

func TestOpenLibraryContactIsOptionalAndValidated(t *testing.T) {
	values := map[string]string{"LITARA_DATABASE_URL": "postgres://h/db"}
	for _, contact := range []string{"", "books-ops@example.org"} {
		values["LITARA_OPEN_LIBRARY_CONTACT"] = contact
		cfg, err := loadFrom(env(values))
		if err != nil || cfg.OpenLibraryContact != contact {
			t.Fatalf("expected optional contact %q, got %v", contact, err)
		}
	}
	values["LITARA_OPEN_LIBRARY_CONTACT"] = "leak-sentinel@example.org\r\nX-Invalid: true"
	_, err := loadFrom(env(values))
	if err == nil || !strings.Contains(err.Error(), "OPEN_LIBRARY_CONTACT") || strings.Contains(err.Error(), "leak-sentinel") {
		t.Fatalf("expected a redacted contact validation error, got %v", err)
	}
}

func TestWebReaderSwitchAndRetiredReaderSettings(t *testing.T) {
	base := map[string]string{"LITARA_DATABASE_URL": "postgres://u@h/db", "LITARA_WEB_DIR": "web"}
	with := func(kv ...string) map[string]string {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	// One hostname is enough (ADR-0131): no reader address or origin is needed, and the reader is on by default.
	c, err := loadFrom(env(with()))
	if err != nil || !c.WebReader || len(c.RetiredReaderVars) != 0 {
		t.Fatalf("defaults: %+v %v", c, err)
	}
	for v, want := range map[string]bool{"on": true, "off": false, "OFF": false, " on ": true} {
		c, err := loadFrom(env(with("LITARA_WEB_READER", v)))
		if err != nil || c.WebReader != want {
			t.Fatalf("LITARA_WEB_READER=%q: %v %v", v, c.WebReader, err)
		}
	}
	for _, v := range []string{"yes", "1", "false", "disabled"} {
		if _, err := loadFrom(env(with("LITARA_WEB_READER", v))); err == nil || !strings.Contains(err.Error(), "WEB_READER must be on or off") {
			t.Fatalf("LITARA_WEB_READER=%q accepted: %v", v, err)
		}
	}
	// The old separate-origin settings no longer stop startup; they are only named for one warning.
	c, err = loadFrom(env(with("LITARA_READER_ADDR", ":8081", "LITARA_PUBLIC_ORIGIN", "https://a.example", "LITARA_READER_ORIGIN", "https://a.example")))
	if err != nil || strings.Join(c.RetiredReaderVars, ",") != "LITARA_READER_ADDR,LITARA_READER_ORIGIN" {
		t.Fatalf("retired settings: %v %v", c.RetiredReaderVars, err)
	}
	if _, err = loadFrom(env(with("LITARA_PUBLIC_ORIGIN", "https://a.example/x"))); err == nil {
		t.Fatal("origin with a path accepted")
	}
}

func TestExtraMediaRoots(t *testing.T) {
	media, library, other := t.TempDir(), t.TempDir(), t.TempDir()
	values := map[string]string{"LITARA_DATABASE_URL": "postgres://h/db", "LITARA_MEDIA_ROOT": media,
		"LITARA_EXTRA_MEDIA_ROOTS": library + string(filepath.ListSeparator) + " " + other + string(filepath.ListSeparator)}
	c, err := loadFrom(env(values))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.MediaRoots(); !slices.Equal(got, []string{media, library, other}) {
		t.Fatalf("roots = %q", got)
	}
	values["LITARA_EXTRA_MEDIA_ROOTS"] = "relative/folder"
	if _, err := loadFrom(env(values)); err == nil || !strings.Contains(err.Error(), "EXTRA_MEDIA_ROOTS must list absolute paths") {
		t.Fatalf("relative extra root: %v", err)
	}
	delete(values, "LITARA_MEDIA_ROOT")
	values["LITARA_EXTRA_MEDIA_ROOTS"] = library
	if _, err := loadFrom(env(values)); err == nil || !strings.Contains(err.Error(), "needs LITARA_MEDIA_ROOT") {
		t.Fatalf("extra root without a media root: %v", err)
	}
}
