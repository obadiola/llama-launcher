package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestIsMMProjName — un fichero es mmproj si su NOMBRE contiene "mmproj" (sin distinguir caja);
// la ruta de carpeta no interviene.
func TestIsMMProjName(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"mmproj-model.gguf", true},
		{"MMPROJ-model.gguf", true},
		{"MmProj.gguf", true},
		{"mmproj.gguf", true},
		{"Qwen2.5-VL-7B-mmproj-f16.gguf", true},
		{filepath.Join("vision", "mmproj-other.gguf"), true},
		{filepath.Join("mmproj", "model-a.gguf"), false}, // solo cuenta el nombre base
		{"model-a.gguf", false},
		{"model-mm.gguf", false},
		{"", false},
	}
	for _, c := range cases {
		if got := isMMProjName(c.name); got != c.want {
			t.Errorf("isMMProjName(%q) = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestScanModelsExcluyeMMProj — el escaneo solo devuelve modelos IA: cualquier .gguf cuyo nombre
// contenga "mmproj" (prefijo, sufijo, sin guion, mayúsculas o en subcarpeta) se omite.
func TestScanModelsExcluyeMMProj(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		"model-a.gguf",
		filepath.Join("sub", "model-b.gguf"),
		"mmproj-model-a.gguf",
		"mmproj.gguf",
		"model-c-mmproj-f16.gguf",
		filepath.Join("sub", "MMPROJ-vision.gguf"),
		"notas.txt",
	}
	for _, f := range files {
		full := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("crear directorio de %s: %v", f, err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatalf("crear %s: %v", f, err)
		}
	}

	got, err := scanModels(dir)
	if err != nil {
		t.Fatalf("scanModels: %v", err)
	}
	want := []string{"model-a.gguf", filepath.Join("sub", "model-b.gguf")}
	if len(got) != len(want) {
		t.Fatalf("scanModels devolvió %v, se esperaba %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("scanModels devolvió %v, se esperaba %v", got, want)
		}
	}
}

// TestScanModelsTamanoDeCarpetaMMProj — una carpeta llamada "mmproj" no excluye los modelos que contiene.
func TestScanModelsCarpetaMMProjNoExcluye(t *testing.T) {
	dir := t.TempDir()
	full := filepath.Join(dir, "mmproj", "model-a.gguf")
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("crear directorio: %v", err)
	}
	if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
		t.Fatalf("crear modelo: %v", err)
	}

	got, err := scanModels(dir)
	if err != nil {
		t.Fatalf("scanModels: %v", err)
	}
	want := filepath.Join("mmproj", "model-a.gguf")
	if len(got) != 1 || got[0] != want {
		t.Fatalf("scanModels devolvió %v, se esperaba [%s]", got, want)
	}
}

// TestLongFlag — la forma canónica de una clave: alias cortos → nombre largo y sin guiones iniciales.
func TestLongFlag(t *testing.T) {
	cases := []struct{ key, want string }{
		{"c", "ctx-size"},
		{"ngl", "n-gpu-layers"},
		{"fa", "flash-attn"},
		{"t", "threads"},
		{"ctk", "cache-type-k"},
		{"ctx-size", "ctx-size"},
		{"--ctx-size", "ctx-size"},
		{"-ngl", "n-gpu-layers"},
		{"temp", "temp"},
		{"Cr", "Cr"}, // los alias distinguen mayúsculas
	}
	for _, c := range cases {
		if got := LongFlag(c.key); got != c.want {
			t.Errorf("LongFlag(%q) = %q, se esperaba %q", c.key, got, c.want)
		}
	}
}

// TestCompleteProfile — defaults rellena SOLO lo ausente: no sobrescribe valores propios, no duplica
// alias (ctx-size bloquea c, flash-attn bloquea fa), es idempotente y no añade nada si el perfil es nil.
func TestCompleteProfile(t *testing.T) {
	defaults := Profile{
		"host":    "127.0.0.1",
		"port":    8080,
		"c":       8192,
		"ngl":     99,
		"t":       8,
		"fa":      "on",
		"api-key": "uuid-default",
	}
	p := Profile{
		"alias":      "gemma-4-long",
		"file":       "gemma.gguf",
		"ctx-size":   "81920", // forma larga de "c"
		"flash-attn": "off",   // forma larga de "fa"
		"port":       "8090",  // propio: no se sobrescribe
		"t":          4,       // propio: no se sobrescribe
	}
	if !completeProfile(p, defaults) {
		t.Fatal("completeProfile: debía añadir claves ausentes")
	}
	if got, _ := String(p, "port"); got != "8090" {
		t.Errorf("port sobrescrito: %q, se esperaba \"8090\"", got)
	}
	if got := Float(p, "t"); got != 4 {
		t.Errorf("t sobrescrito: %v, se esperaba 4", got)
	}
	if _, ok := p["c"]; ok {
		t.Error(`se añadió "c" aunque el perfil ya tiene "ctx-size" (flag duplicado)`)
	}
	if _, ok := p["fa"]; ok {
		t.Error(`se añadió "fa" aunque el perfil ya tiene "flash-attn" (flag duplicado)`)
	}
	if got, _ := String(p, "api-key"); got != "uuid-default" {
		t.Errorf("api-key ausente: %q", got)
	}
	if got, _ := String(p, "host"); got != "127.0.0.1" {
		t.Errorf("host ausente: %q", got)
	}
	if got := Float(p, "ngl"); got != 99 {
		t.Errorf("ngl ausente: %v", got)
	}
	if got, _ := String(p, "alias"); got != "gemma-4-long" {
		t.Errorf("alias modificado: %q", got)
	}
	if completeProfile(p, defaults) {
		t.Error("completeProfile no es idempotente: la segunda pasada no debe cambiar nada")
	}
	if completeProfile(nil, defaults) {
		t.Error("completeProfile(nil, defaults) debe devolver false")
	}
	if completeProfile(Profile{"alias": "x"}, nil) {
		t.Error("completeProfile con defaults vacío debe devolver false")
	}
}

// TestUpdateCompletaDefaultsDelJSONCompanero — [U] añade el perfil del JSON compañero Y le completa con
// cfg.Defaults las claves que el JSON no define (api-key, host, t…), sin duplicar alias de flags.
func TestUpdateCompletaDefaultsDelJSONCompanero(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "model-a.gguf"), []byte("x"), 0o644); err != nil {
		t.Fatalf("crear modelo: %v", err)
	}
	companion := `[{"alias":"A","ctx-size":"4096","jinja":true}]`
	if err := os.WriteFile(filepath.Join(dir, "model-a.json"), []byte(companion), 0o644); err != nil {
		t.Fatalf("crear JSON compañero: %v", err)
	}
	cfg := &Config{
		ModelsDir: dir,
		ServerBin: "llama-server",
		Defaults:  Profile{"host": "127.0.0.1", "port": 8080, "c": 8192, "t": 8, "api-key": "uuid-default"},
	}
	path := filepath.Join(dir, "config.json")
	if err := Update(path, cfg); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.Profiles) != 1 {
		t.Fatalf("se esperaba 1 perfil, hay %d", len(got.Profiles))
	}
	p := got.Profiles[0]
	if v, _ := String(p, "ctx-size"); v != "4096" {
		t.Errorf("ctx-size del JSON perdido: %q", v)
	}
	if b, _ := p["jinja"].(bool); !b {
		t.Error("jinja del JSON perdido")
	}
	if v, _ := String(p, "file"); v != "model-a.gguf" {
		t.Errorf("file = %q, se esperaba model-a.gguf", v)
	}
	if _, ok := p["c"]; ok {
		t.Error(`no debe añadirse "c" cuando el JSON ya usa "ctx-size"`)
	}
	if v, _ := String(p, "api-key"); v != "uuid-default" {
		t.Errorf("no se completó api-key desde defaults: %q", v)
	}
	if v, _ := String(p, "host"); v != "127.0.0.1" {
		t.Errorf("no se completó host desde defaults: %q", v)
	}
	if f := Float(p, "t"); f != 8 {
		t.Errorf("no se completó t desde defaults: %v", f)
	}
	if f := Float(p, "port"); f != 8080 {
		t.Errorf("no se completó port desde defaults: %v", f)
	}
}

// TestUpdateCompletaPerfilesExistentes — [U] completa también los perfiles ya guardados (p. ej. añadidos
// por un JSON compañero en una versión anterior) sin sobrescribir sus valores.
func TestUpdateCompletaPerfilesExistentes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "m.gguf"), []byte("x"), 0o644); err != nil {
		t.Fatalf("crear modelo: %v", err)
	}
	cfg := &Config{
		ModelsDir: dir,
		ServerBin: "llama-server",
		Defaults:  Profile{"host": "127.0.0.1", "port": 8080, "c": 8192, "t": 8, "api-key": "uuid-default"},
		Profiles:  []Profile{{"alias": "m", "file": "m.gguf", "port": "9000", "n-gpu-layers": "all"}},
	}
	path := filepath.Join(dir, "config.json")
	if err := Update(path, cfg); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.Profiles) != 1 {
		t.Fatalf("se esperaba 1 perfil, hay %d", len(got.Profiles))
	}
	p := got.Profiles[0]
	if v, _ := String(p, "port"); v != "9000" {
		t.Errorf("port sobrescrito: %q, se esperaba \"9000\"", v)
	}
	if _, ok := p["ngl"]; ok {
		t.Error(`no debe añadirse "ngl" cuando el perfil ya tiene "n-gpu-layers"`)
	}
	if v, _ := String(p, "api-key"); v != "uuid-default" {
		t.Errorf("no se completó api-key: %q", v)
	}
	if f := Float(p, "t"); f != 8 {
		t.Errorf("no se completó t: %v", f)
	}
	if f := Float(p, "c"); f != 8192 {
		t.Errorf("no se completó c: %v", f)
	}
}

// TestSortProfilesByAlias — orden alfabético por alias sin distinguir mayúsculas; sin alias se usa el
// nombre del fichero y los alias repetidos se desempatan por "file".
func TestSortProfilesByAlias(t *testing.T) {
	profiles := []Profile{
		{"alias": "zeta", "file": "z.gguf"},
		{"alias": "Beta", "file": "b.gguf"},
		{"alias": "alpha", "file": "a2.gguf"},
		{"alias": "alpha", "file": "a.gguf"},
		{"file": "m.gguf"}, // sin alias: ordena por file
	}
	sortProfilesByAlias(profiles)
	want := []string{"alpha|a.gguf", "alpha|a2.gguf", "Beta|b.gguf", "|m.gguf", "zeta|z.gguf"}
	if len(profiles) != len(want) {
		t.Fatalf("se esperaban %d perfiles, hay %d", len(want), len(profiles))
	}
	for i, w := range want {
		alias, _ := String(profiles[i], "alias")
		file, _ := String(profiles[i], "file")
		if got := alias + "|" + file; got != w {
			t.Errorf("posición %d = %q, se esperaba %q", i, got, w)
		}
	}
}

// TestUpdateOrdenaPerfilesPorAlias — [U] deja config.json ordenado alfabéticamente por alias, mezclando
// perfiles ya existentes con los añadidos desde el JSON compañero.
func TestUpdateOrdenaPerfilesPorAlias(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"m1.gguf", "m2.gguf", "m3.gguf"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatalf("crear %s: %v", f, err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "m3.json"), []byte(`{"alias":"mu"}`), 0o644); err != nil {
		t.Fatalf("crear JSON compañero: %v", err)
	}
	cfg := &Config{
		ModelsDir: dir,
		ServerBin: "llama-server",
		Defaults:  Profile{"t": 8},
		Profiles: []Profile{
			{"alias": "zeta", "file": "m1.gguf"},
			{"alias": "Alfa", "file": "m2.gguf"},
		},
	}
	path := filepath.Join(dir, "config.json")
	if err := Update(path, cfg); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []string{"Alfa", "mu", "zeta"}
	if len(got.Profiles) != len(want) {
		t.Fatalf("se esperaban %d perfiles, hay %d", len(want), len(got.Profiles))
	}
	for i, w := range want {
		alias, _ := String(got.Profiles[i], "alias")
		if alias != w {
			t.Errorf("posición %d = %q, se esperaba %q", i, alias, w)
		}
	}
}
