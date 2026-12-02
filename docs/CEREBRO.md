# CEREBRO.md — llama-launcher

> Memoria externa · **snapshot compacto** (2026-12-02). Historial detallado en `docs/CEREBRO.md.old`.
> App de consola Go (stdlib-only, cero dependencias) que gestiona perfiles de modelos GGUF y los lanza con
> `llama-server` (llama.cpp). Windows/Linux · Go ≥ 1.24 · versión actual **1.2.5**.

## 1. Estado Actual y Tareas

- [x] Menú de consola completo sobre `config.json` v3 (`modelsDir`, `serverBin`, `defaults`, `profiles`), junto al ejecutable.
- [x] `[U]` único escaneo: recursivo, `.gguf`, JSON compañero, `defaults` heredados, `markMissing`.
- [x] `[R]` relee `config.json` sin escanear · `[S]` genera `preset.ini` + router llama-server · `[n]` lanzamiento directo.
- [x] Exclusiones de escaneo: cualquier `.gguf` con `mmproj` en el nombre (`isMMProjName`) + tests.
- [x] Rutas de fichero de modelo (`mmproj`, `lora`…) resueltas contra `modelsDir` en `[n]` y en el preset `[S]`.
- [x] `shortFlags` completo (68 alias de un guion) desde `tools/server/README.md` de llama.cpp.
- [x] `[U]` completa CADA perfil (nuevo del JSON compañero y ya existente) con las claves de `defaults` que le
      falten, sin sobrescribir y sin duplicar alias (`c` ↔ `ctx-size`, `ngl` ↔ `n-gpu-layers`, `fa` ↔ `flash-attn`).
- [x] `[U]` reordena `profiles` alfabéticamente por `alias` (sin distinguir mayúsculas; desempate por `file`, orden estable).
- [x] Ejecutable Windows generado y verificado (2026-12-03): `go build -o llama-launcher.exe ./cmd/llama-launcher` → 4.897.792 bytes; arranca, menú v1.2.5, sale con `0` y sin escapes ANSI en pipe (SHA-256 BD133D8D…7AB3A16).
- [ ] Sin tareas abiertas. Mejoras propuestas en §3.
- Validación de referencia: `gofmt -l ./cmd ./internal` vacío · `go vet ./...` · `go test ./...` · `go build -o llama-launcher.exe ./cmd/llama-launcher`.

## 2. Arquitectura y Contratos (Firmas aprobadas)

```
cmd/llama-launcher/main.go   package main
internal/config/config.go    package config   (config.json)
internal/preset/preset.go    package preset   (preset.ini, modo [S])
internal/runner/runner.go    package runner   (flags + ejecución)
internal/runner/runner_test.go               (tests de runner)
internal/config/config_test.go               (tests de config)
internal/ui/ui.go + term_windows.go + term_unix.go   package ui
go.mod · config.json · README.md · docs/ · .vscode/
```

Imports: `llama-launcher/internal/{config,preset,runner,ui}`. Único estado global: `ui.stdinReader`.

### internal/config
- `const FileName = "config.json"` — nombre; la ruta SIEMPRE vía `Path()`.
- `type Profile = map[string]any` — perfil de esquema abierto (claves extra se conservan).
- `type Config struct { ModelsDir, ServerBin string; Defaults Profile; Profiles []Profile }` — tags `modelsDir`/`serverBin`/`defaults`/`profiles`.
- `func Default() *Config` — `models` + `llama-server` + `builtinDefaults()` + `profiles: []` (SIN escaneo).
- `func Dir() string` · `func Path() string` — directorio del ejecutable / `<Dir()>/config.json`.
- `func Load(path string) (*Config, error)` — `nil,nil` si no existe; recorta BOM, sanea backslashes Windows (persiste la corrección), completa `defaults` si faltan claves.
- `func Save(path string, cfg *Config) error` — `MarshalIndent` 2 espacios + `\n` final.
- `func Update(path string, cfg *Config) error` — escaneo → `ensureDefaults` → `markMissing` → altas (JSON compañero o `defaultProfile(m, cfg.Defaults)`) → `completeProfile(p, cfg.Defaults)` en TODOS los perfiles → `sortProfilesByAlias` → `Save`.
- `func ModelsDirAbs(modelsDir string) string` — absoluto tal cual; relativo → junto al ejecutable.
- `func ResolveModelPath(path, modelsDirAbs string) string` — vacía/absoluta/URL (`://`) intacta; relativa → bajo `modelsDirAbs`. Compartida con runner y preset.
- `func String(p Profile, key string) (string, bool)` · `func Bool(p Profile, key string) bool` · `func Float(p Profile, key string) float64` (acepta string numérico).
- `func Enabled(entries []Profile) []Profile` — filtra `disabled: true` conservando orden.
- `var flagAliases map[string]string` — alias corto → nombre largo de llama.cpp: `c`→`ctx-size`, `ngl`→`n-gpu-layers`, `fa`→`flash-attn`, `t`→`threads`, `tb`→`threads-batch`, `b`→`batch-size`, `ub`→`ubatch-size`, `n`→`n-predict`, `np`→`parallel`, `ctk`→`cache-type-k`, `ctv`→`cache-type-v`, `s`→`seed`.
- `func LongFlag(key string) string` — nombre canónico de una clave: quita guiones iniciales y traduce alias cortos; lo usan `preset.iniKey` y `completeProfile` (claves equivalentes).
- `func completeProfile(p Profile, defaults Profile) bool` — añade a `p` SOLO las claves de `defaults` ausentes (nunca sobrescribe; salta las que ya tienen alias equivalente en el perfil); true = hubo cambios. Idempotente.
- `func sortProfilesByAlias(profiles []Profile)` — reordena in situ por alias en minúsculas (vacío → `file`); desempate por `file` y luego orden original (`sort.SliceStable`).
- Internas: `scanModels`, `isMMProjName`, `builtinDefaults`, `newUUID`, `ensureDefaults`, `defaultProfile`, `markMissing`, `normalizeModelPath`, `companionJSONPath`, `profileFromCompanionJSON`, `sanitizeJSONBackslashes`, `sortedKeys`, `profileSortKey`, `utf8BOM`.

### internal/runner
- `var shortFlags map[string]bool` — alias de UN guion (68 claves ≥2 letras: `fa`, `ngl`, `ctk`, `np`, `cb`, `mm`…); 1 letra → `-`; 2+ sin alias → `--`; clave con `-` se usa tal cual (sensible a mayúsculas: `Cr` ≠ `cr`).
- `var pathFlags map[string]bool` — claves de RUTA: `mmproj`, `lora`, `control-vector`, `grammar-file`, `chat-template-file`, `model-draft`.
- `func BuildArgs(p config.Profile, cfg *config.Config) ([]string, error)` — `bin -m <modelsDir>/file --alias <alias>` + resto de claves ordenadas: omite `alias|file|disabled`, bool `false` omitido, bool `true` → SOLO el flag, arrays expandidos elemento a elemento, claves de ruta resueltas con `resolvePathValue`; mapas anidados o tipos no soportados → warning + omisión.
- `func ResolveServerBin(bin string) (string, error)` — absoluto tal cual, relativo → `config.Dir()`, `exec.LookPath`, fallback Windows `llama-server.exe`.
- `func RunServer(args []string) (exitCode int, interrupted bool, err error)` — primer plano, Ctrl+C reenviado al hijo (delega en `RunServerIn("", args)`).
- `func RunServerIn(dir string, args []string) (exitCode int, interrupted bool, err error)` — idem con `cmd.Dir` (vacío = actual); error si `args` vacío.
- Internas: `flagPrefix`, `formatJSONValue`, `resolvePathValue`. Tests: `runner_test.go`.

### internal/preset (modo `[S]`)
- `const FileName = "preset.ini"` · `func Path(modelsDirAbs string) string` · `func Build(cfg *config.Config) string` · `func Save(path string, cfg *config.Config) error`.
- `ownKeys` (NO se escriben): `alias`, `file`, `model`, `disabled`, `host`, `port`, `api-key`.
- `shortKeys` ELIMINADO: `iniKey` delega en `config.LongFlag` (tabla única `config.flagAliases`: `c`→`ctx-size`, `ngl`→`n-gpu-layers`, `fa`→`flash-attn`, `t`→`threads`, `tb`→`threads-batch`, `b`→`batch-size`, `ub`→`ubatch-size`, `n`→`n-predict`, `np`→`parallel`, `ctk`→`cache-type-k`, `ctv`→`cache-type-v`, `s`→`seed`).
- Internas: `sectionName`, `uniqueSectionName` (alias duplicados → `-2`, `-3`…), `options`, `sortedProfileKeys`, `iniKey`, `resolveModelPath`, `formatValue`.

### internal/ui
- `const AppName = "llama-launcher"` · `const AppVersion = "1.2.5"` (único sitio a tocar al publicar).
- `const ColorCyan = "36"` (fichero del modelo) · `const ColorYellow = "33"` (`host:puerto`).
- `func PrintHeader()` · `func Color(s, code string) string` · `func ReadLine() (string, bool)` (absorbe `\r\n` y BOM) · `func Pause(prompt string)` · `func ClearScreen()` (por plataforma; no-op si stdout no es consola).
- Internas: `isTerminal`, `colorEnabled`, y en Windows `enableVT` + `vtOnce`/`vtOK`.

### cmd/llama-launcher
- `const serverModeHost = "0.0.0.0"` · `const serverModePort = "8080"`.
- `func main()` — `config.Path()` → `config.Load` (error → exit 1); `nil` → `config.Default()` + `config.Save`; `menuLoop`.
- `func menuLoop(path string, cfg *config.Config)` — limpia + cabecera + menú + `Introduce un código: `; número → `runProfile`; `u/U` → `config.Update` (único escaneo); `r/R` → `refreshConfig`; `s/S` → `startServerMode`; `0` → salir; vacío → repintar; otro → aviso + `ui.Pause`.
- `func refreshConfig(path string, cfg *config.Config) error` — `config.Load` + `*cfg = *reloaded`; error si inválido/ausente (config en memoria intacta).
- `func runProfile(cfg *config.Config, p config.Profile)` — stat del `.gguf` → `runner.BuildArgs` → `runArgs("", args)`.
- `func startServerMode(cfg *config.Config)` — exige habilitados; `preset.Save`; `ResolveServerBin`; args `[bin, --models-preset, <preset>, --port, 8080, --host, 0.0.0.0]`; `runArgs(config.Dir(), args)`.
- `func runArgs(dir string, args []string)` — imprime `$ comando`, ejecuta y pausa solo si `exitCode != 0 && !interrupted`.
- `func printMenu(entries []config.Profile)` — `N) alias — <file cian> (<host:puerto amarillo>)`; pies `[U]`/`[R]`/`[S]`/`[0]`.

## 3. Banco de Ideas / Funciones Pendientes de Implementar

- `func checkDuplicatePort(entries []Profile) []string` — avisar de puertos repetidos en el menú (sin bloquear).
- Log opcional a `llama-launcher.log` (`os.Create` + timestamps).
- `cmd.Env` con `CHCP 65001` si hay conflicto cp1252 ↔ UTF-8 en consola.
- Ampliar `shortFlags`/`preset.shortKeys` cuando llama.cpp añada alias (`ts`, `sm`, `mg`, `cb`, `md`… aún sin normalizar en el INI).
- Validar en real: `alias` repetido / `--alias` duplicado en llama.cpp.
- `extra_args` con elementos numéricos: reusar `formatJSONValue` (cubierto por diseño; verificar).
- `-tags` de build para rutas por plataforma.
- `fakeserver.go` fuera del módulo para pruebas de flujo (variante A: imprime y duerme; variante B: `os.Exit(2)`).
- Borrar el `main.exe` obsoleto de la raíz (build antiguo, ignorado por `.gitignore`): el artefacto oficial es `llama-launcher.exe`.

## 4. Decisiones Técnicas y Restricciones

- SOLO stdlib (os, exec, context, signal, bufio, encoding/json, filepath, sort, strconv, strings, math, errors, fmt, io, syscall). Sin CGO.
- Sin shell nunca: `exec.CommandContext` con argumentos exactos (rutas con espacios OK).
- `config.json` SIEMPRE junto al ejecutable y creado solo si no existe (defaults + `profiles: []`, sin escaneo). `scanModels` SOLO en `[U]`.
- `map[string]any`: esquema abierto sin pérdida de claves; al guardar, `encoding/json` ordena las claves de mapa alfabéticamente (aceptado).
- `defaults` es plantilla de los modelos NUEVOS; `api-key` = UUID v4 (`crypto/rand`, fallback al reloj) heredado por todos los perfiles nuevos; `Load` solo reescribe si faltaban claves (idempotente).
- `[U]` completa además los perfiles YA existentes con las claves de `defaults` que falten (nunca sobrescribe), y no añade una clave corta si el perfil ya usa su forma larga: `c`↔`ctx-size`, `ngl`↔`n-gpu-layers`, `fa`↔`flash-attn`… (evita flags duplicados y contradictorios en llama-server). `[R]` no completa ni escribe.
- `[U]` es el único sitio que ORDENA: `profiles` queda alfabético por `alias` (minúsculas) → el orden manual de `config.json` se pierde al escanear; entre [`U`]s el menú respeta el orden del archivo.
- `[U]`: `markMissing` pone `disabled:true` a los perfiles cuyo `file` no aparece; NUNCA reactiva ni borra. Comparación `strings.ToLower(filepath.ToSlash(rel))`.
- Proyectores multimodales fuera del escaneo: `isMMProjName` descarta todo `.gguf` cuyo NOMBRE contenga `mmproj` (`mmproj-*`, `*-mmproj*`, `mmproj.gguf`; una carpeta `mmproj/` no excluye). Consecuencia aceptada: un perfil cuyo `file` sea un mmproj pasa a `disabled:true` (lo correcto es la clave `mmproj` dentro del perfil del modelo).
- `[R]` solo relee: sin escaneo y sin escribir. Para altas/ocultar ausentes, `[U]`.
- `mmproj` y demás claves de ruta se envían con ruta COMPLETA bajo `modelsDir` (URLs/absolutas intactas): llama-server resuelve relativas contra SU cwd.
- Preset `[S]`: secciones `[alias]`, un valor por clave, claves desconocidas abortan la carga → no se escriben `host`/`port`/`api-key`/`alias`/`disabled`; `file` → `model` con ruta absoluta; claves cortas normalizadas a largas (si dos colisionan gana la última alfabética); arrays/mapas → omitidos con warning.
- Tipos: en memoria `defaultProfile` usa `int`/`bool`; desde JSON `float64`/`bool` → `formatJSONValue` acepta ambos; bool `true` → flag SIN valor.
- Menú por LÍNEAS (sin cursor de teclas): número lanza directo, ENTER/vacío repinta, aviso "Opción no válida." + `Pause` antes de repintar; `bufio.Reader` único compartido con `Pause`.
- Pantalla: `ClearScreen` + `PrintHeader` en cada repintado (Windows: ANSI VT vía `SetConsoleMode`, fallback `cmd /c cls`); en pipes/tests no se limpia ni se emiten escapes ni colores.
- Señales: `signal.Notify(os.Interrupt, syscall.SIGTERM)`; Ctrl+C reenviado al hijo; salida por señal ≠ error (sin `Pause`).
- Windows: backslashes simples en `config.json` se sanean y se persisten; BOM UTF-8 tolerado en archivo y en stdin.
- Targets: Windows (consola) y Linux; Go ≥ 1.24; `AppVersion` 1.2.5.


