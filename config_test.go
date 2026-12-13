package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestConfigOmitsEmptyOptionalFields(t *testing.T) {
	data, err := json.Marshal(normalizeConfig(defaultAppConfig()))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, key := range []string{"z3Path", "roots", "impureCalls"} {
		if strings.Contains(text, `"`+key+`"`) {
			t.Errorf("unexpected %s in config: %s", key, text)
		}
	}
}

func TestConfigKeepsNonEmptyZ3Path(t *testing.T) {
	cfg := defaultAppConfig()
	cfg.Z3Path = `C:\Python313`
	data, err := json.Marshal(normalizeConfig(cfg))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, `"z3Path":"C:\\Python313"`) {
		t.Errorf("missing z3Path in %s", text)
	}
	if strings.Contains(text, `"roots"`) || strings.Contains(text, `"impureCalls"`) {
		t.Errorf("roots/impureCalls must never be persisted: %s", text)
	}
}

// Root variables and non-pure function lists are per-analysis input, not
// settings: they must not survive a restart. Unknown keys in an existing file
// are ignored, and rewriting the config drops them.
func TestConfigIgnoresRootsAndImpureCalls(t *testing.T) {
	var cfg appConfig
	body := `{"width":16,"language":"zh","roots":"a1;a2","impureCalls":"foo"}`
	if err := json.Unmarshal([]byte(body), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 16 || cfg.Language != "zh" {
		t.Fatalf("known fields lost: %+v", cfg)
	}
	data, err := json.Marshal(normalizeConfig(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if text := string(data); strings.Contains(text, "roots") || strings.Contains(text, "impureCalls") {
		t.Errorf("lists leaked back into config: %s", text)
	}
}

// Notepad writes a UTF-8 BOM; a BOM used to fail json.Unmarshal and silently
// reset the whole configuration.
func TestConfigFileWithBOM(t *testing.T) {
	body := `{"width":16,"language":"zh","z3Path":"C:\\Python313"}`
	var raw appConfig
	if err := json.Unmarshal([]byte("\ufeff"+body), &raw); err == nil {
		t.Skip("encoding/json accepted the BOM; nothing to guard")
	}
	data := []byte(strings.TrimPrefix("\ufeff"+body, "\ufeff"))
	var cfg appConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("BOM-stripped config still fails: %v", err)
	}
	if cfg.Width != 16 || cfg.Language != "zh" || cfg.Z3Path != `C:\Python313` {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

// End-to-end check against a real file next to the test binary.
func TestConfigFileRoundTrip(t *testing.T) {
	path, err := configFilePath()
	if err != nil {
		t.Fatal(err)
	}
	if prev, err := os.ReadFile(path); err == nil {
		defer os.WriteFile(path, prev, 0o644)
	} else {
		defer os.Remove(path)
	}

	cfg := defaultAppConfig()
	cfg.Width = 16
	cfg.Language = "zh"
	if err := writeAppConfig(cfg); err != nil {
		t.Fatal(err)
	}
	back := loadAppConfig()
	if back.Width != 16 || back.Language != "zh" {
		t.Fatalf("basic fields lost: %+v", back)
	}

	// Same content with the BOM Notepad adds: the settings must survive.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append([]byte("\ufeff"), data...), 0o644); err != nil {
		t.Fatal(err)
	}
	bom := loadAppConfig()
	if bom.Width != 16 || bom.Language != "zh" {
		t.Fatalf("BOM file reset the config: %+v", bom)
	}
}
