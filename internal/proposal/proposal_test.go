package proposal

import (
	"errors"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ImJustDoingMyPart/maestro/internal/i18n"
	"github.com/ImJustDoingMyPart/maestro/internal/redact"
)

func TestMain(m *testing.M) {
	i18n.Set(i18n.ES)
	os.Exit(m.Run())
}

const compose = `services:
  app:
    image: ghcr.io/acme/app:1.2
    environment:
      DB_PASSWORD: hunter2-de-verdad
      LOG_LEVEL: info
    ports:
      - "8080:80"
  db:
    image: postgres:16
    environment:
      - POSTGRES_PASSWORD=otra-clave-secreta
      - TZ=America/Montevideo
`

func shown(real string) string {
	var r redact.Redactor
	return r.Compose(real)
}

func TestLocate(t *testing.T) {
	for _, c := range []struct {
		name  string
		edits []Edit
		want  string // lo que tiene que quedar; "" si es un error
		err   string
	}{
		{"una línea", []Edit{{"app:1.2", "app:1.3"}}, "    image: ghcr.io/acme/app:1.3\n", ""},
		{"varias líneas", []Edit{{"    ports:\n      - \"8080:80\"\n", "    ports:\n      - \"8081:80\"\n      - \"8443:443\"\n"}}, "      - \"8081:80\"\n      - \"8443:443\"\n  db:", ""},
		{"borrar una línea", []Edit{{"      LOG_LEVEL: info\n", ""}}, "", "censurado"}, // la de abajo no, pero ver el caso siguiente
		{"seguido sobre lo anterior", []Edit{{"app:1.2", "app:1.3"}, {"app:1.3", "app:1.4"}}, "app:1.4", ""},
		{"al lado de una censurada", []Edit{{"      LOG_LEVEL: info\n", "      LOG_LEVEL: debug\n"}}, "hunter2-de-verdad\n      LOG_LEVEL: debug\n    ports", ""},
		{"no está", []Edit{{"app:9", "app:1.3"}}, "", "no está en el archivo"},
		{"repetido", []Edit{{"    image: ", "    image: x"}}, "", "más de una vez"},
		{"repetido encimado", []Edit{{"  ", "   "}}, "", "vacío"},
		{"línea censurada", []Edit{{"DB_PASSWORD: [censurado]", "DB_PASSWORD: nueva"}}, "", "línea 5 tiene un valor censurado"},
		{"nombre en una censurada", []Edit{{"DB_PASSWORD", "DB_PASS"}}, "", "valor censurado"},
		{"tramo que pasa por una censurada", []Edit{{"    environment:\n      DB_PASSWORD: [censurado]\n      LOG_LEVEL: info", "x"}}, "", "valor censurado"},
		{"escribe la marca", []Edit{{"LOG_LEVEL: info", "LOG_LEVEL: [censurado]"}}, "", "marca de censura"},
		{"escribe la marca en inglés", []Edit{{"LOG_LEVEL: info", "LOG_LEVEL: [redacted]"}}, "", "marca de censura"},
		{"invierte la lectura", []Edit{{"LOG_LEVEL: info", "LOG_LEVEL: \u202einfo"}}, "", "invisible"},
		{"retorno de carro", []Edit{{"LOG_LEVEL: info", "LOG_LEVEL: x\rLOG_LEVEL: info"}}, "", "invisible"},
		{"sin cambios", []Edit{{"LOG_LEVEL: info", "LOG_LEVEL: info"}}, "", "no cambian nada"},
		{"ninguno", nil, "", "no hay reemplazos"},
		{"vacío", []Edit{{"", "x"}}, "", "vacío"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ops, got, err := Locate(compose, shown(compose), c.edits)
			if c.name == "borrar una línea" {
				// Borrar entera una línea no toca la de abajo si el texto
				// termina en su salto: la línea que sigue queda igual.
				if err != nil || strings.Contains(got, "LOG_LEVEL") || !strings.Contains(got, "verdad\n    ports:") {
					t.Fatalf("borrar una línea: %v\n%s", err, got)
				}
				return
			}
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("err = %v, quería %q", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got, c.want) {
				t.Errorf("falta %q en:\n%s", c.want, got)
			}
			if again, err := Apply(compose, ops); err != nil || again != got {
				t.Errorf("Apply no da lo mismo: %v", err)
			}
			if back, err := Revert(got, ops); err != nil || back != compose {
				t.Errorf("Revert no vuelve al original: %v\n%s", err, back)
			}
		})
	}
}

// Buscar en el archivo real y no en el censurado dejaría adivinar: el error
// de una clave acertada tiene que ser el mismo que el de una errada.
func TestLocateNoConfirmaSecretos(t *testing.T) {
	try := func(guess string) string {
		_, _, err := Locate(compose, shown(compose), []Edit{{"DB_PASSWORD: " + guess, "x"}})
		if err == nil {
			t.Fatalf("%q pasó", guess)
		}
		return err.Error()
	}
	if a, b := try("hunter2-de-verdad"), try("cualquier-otra-cosa"); a != b {
		t.Errorf("el error distingue la clave buena: %q y %q", a, b)
	}
}

// Con reemplazos al azar, las líneas censuradas quedan siempre como estaban
// y los Op nunca llevan un secreto.
func TestLocateAlAzar(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	sh := shown(compose)
	secrets := []string{"      DB_PASSWORD: hunter2-de-verdad", "      - POSTGRES_PASSWORD=otra-clave-secreta"}
	done := 0
	for range 20000 {
		i := rng.IntN(len(sh))
		j := min(len(sh), i+1+rng.IntN(80))
		repl := []string{"", "x", "\n", "x\n", "\nx", "a\nb\n"}[rng.IntN(6)]
		ops, got, err := Locate(compose, sh, []Edit{{sh[i:j], repl}})
		if err != nil {
			continue
		}
		done++
		lines := strings.Split(got, "\n")
		for _, s := range secrets {
			if !slices.Contains(lines, s) {
				t.Fatalf("[%d:%d] → %q rompió %q:\n%s", i, j, repl, s, got)
			}
		}
		for _, op := range ops {
			if strings.Contains(strings.Join(slices.Concat(op.Old, op.New), "\n"), "hunter2") {
				t.Fatalf("un Op lleva el secreto: %+v", op)
			}
		}
		if back, err := Revert(got, ops); err != nil || back != compose {
			t.Fatalf("Revert: %v", err)
		}
	}
	if done < 1000 {
		t.Errorf("solo %d reemplazos válidos: la prueba no prueba nada", done)
	}
}

func TestApplyOtroArchivo(t *testing.T) {
	ops, got, err := Locate(compose, shown(compose), []Edit{{"app:1.2", "app:1.3"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(got, ops); !errors.Is(err, errMoved) {
		t.Errorf("aplicar dos veces: %v", err)
	}
	if _, err := Apply("", ops); !errors.Is(err, errMoved) {
		t.Errorf("archivo vacío: %v", err)
	}
}

func TestPrecheck(t *testing.T) {
	const base = "services:\n  a:\n    image: x\n    env_file: [./a.env]\n"
	for _, c := range []struct {
		name, after string
		ok          bool
	}{
		{"nada nuevo", "services:\n  a:\n    image: y\n    env_file: [./a.env]\n", true},
		{"la saca", "services:\n  a:\n    image: y\n", true},
		{"el mismo con otra forma", "services:\n  a:\n    image: x\n    env_file:\n      - path: ./a.env\n        required: false\n", true},
		{"otro archivo", "services:\n  a:\n    image: x\n    env_file: [./a.env, /etc/shadow]\n", false},
		{"otro archivo como mapa", "services:\n  a:\n    image: x\n    env_file: [{path: /etc/shadow}]\n", false},
		{"por un alias", "x-f: &f /etc/shadow\nservices:\n  a:\n    image: x\n    env_file: *f\n", false},
		{"por un merge", "x-f: &f {env_file: /etc/shadow}\nservices:\n  a:\n    image: x\n    <<: *f\n", false},
		{"clave entre comillas", "services:\n  a:\n    image: x\n    \"env_file\": /etc/shadow\n", false},
		{"include", "include: [https://example.org/x.git]\n" + base, false},
		{"extends de otro archivo", "services:\n  a:\n    extends: {file: /otro.yml, service: a}\n", false},
		{"extends del mismo", "services:\n  b: {image: x}\n  a:\n    extends: {service: b}\n", true},
		{"label_file", base + "    label_file: /etc/passwd\n", false},
		{"segundo documento", base + "---\nservices:\n  a:\n    env_file: /etc/shadow\n", false},
		{"clave repetida", base + "    env_file: /etc/shadow\n", false},
		{"no es YAML", "services: [\n", false},
		{"no es un compose", "hola\n", false},
	} {
		if err := Precheck(base, c.after); (err == nil) != c.ok {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
	// Con el de antes roto se puede proponer el arreglo.
	if err := Precheck("services:\n  a:\n   image: [x\n", "services:\n  a:\n    image: x\n"); err != nil {
		t.Errorf("arreglo de un compose roto: %v", err)
	}
}

func TestRisks(t *testing.T) {
	const base = "services:\n  a:\n    image: x:1\n    volumes: [datos:/d, ./conf:/c]\n    ports: [\"80:80\"]\n    environment:\n      - CLAVE=${DB_PASSWORD}\nvolumes:\n  datos:\n"
	for _, c := range []struct {
		name, old, new string
		want           []Risk
	}{
		{"inocente", "CLAVE=", "OTRA=1\n      - CLAVE=", nil},
		{"imagen", "x:1", "x:2", []Risk{{RiskImage, "a", "x:2"}}},
		{"privilegiado", "x:1", "x:1\n    privileged: true", []Risk{{RiskPrivileged, "a", ""}}},
		{"privilegiado con variable", "x:1", "x:1\n    privileged: ${P:-true}", []Risk{{RiskPrivileged, "a", ""}}},
		{"no privilegiado", "x:1", "x:1\n    privileged: false", nil},
		{"socket", "datos:/d", "datos:/d, /var/run/docker.sock:/s", []Risk{{RiskSocket, "a", "/var/run/docker.sock"}}},
		{"socket como mapa", "datos:/d", "datos:/d, {type: bind, source: /run/docker.sock, target: /s}", []Risk{{RiskSocket, "a", "/run/docker.sock"}}},
		{"la raíz", "datos:/d", "datos:/d, /:/host", []Risk{{RiskMount, "a", "/"}}},
		{"carpeta en una variable", "datos:/d", "datos:/d, \"${X:-/etc}:/e\"", []Risk{{RiskMount, "a", "${X:-/etc}:/e"}}},
		{"volumen con nombre", "datos:/d", "datos:/d, datos:/e", []Risk{{RiskOther, "a", "volumes: datos:/e"}}},
		{"volumen que es una carpeta", "  datos:\n", "  datos:\n    driver_opts: {type: none, o: bind, device: /}\n", []Risk{{RiskMount, "", `volumes.datos: {"device":"/","o":"bind","type":"none"}`}}},
		{"red del host", "x:1", "x:1\n    network_mode: host", []Risk{{RiskNamespace, "a", "network_mode: host"}}},
		{"pid del host", "x:1", "x:1\n    pid: host", []Risk{{RiskNamespace, "a", "pid: host"}}},
		{"capacidad", "x:1", "x:1\n    cap_add: [SYS_ADMIN]", []Risk{{RiskCapability, "a", "cap_add: SYS_ADMIN"}}},
		{"puerto", "\"80:80\"", "\"80:80\", \"22:22\"", []Risk{{RiskPort, "a", "22:22"}}},
		{"root", "x:1", "x:1\n    user: \"0:0\"", []Risk{{RiskRoot, "a", "0:0"}}},
		{"hook", "x:1", "x:1\n    post_start: [{command: id}]", []Risk{{RiskRun, "a", `post_start: {"command":"id"}`}}},
		{"secreto en otro lado", "x:1", "x:1\n    command: echo $${DB_PASSWORD}", []Risk{{RiskCommand, "a", "command: echo $${DB_PASSWORD}"}, {RiskSecret, "", "DB_PASSWORD"}}},
		{"servicio nuevo", "volumes:\n  datos:", "  b:\n    image: y\nvolumes:\n  datos:", []Risk{{RiskService, "b", ""}, {RiskImage, "b", "y"}}},
		{"por un merge", "services:", "x-p: &p {privileged: true}\nservices:\n  b:\n    <<: *p", []Risk{{RiskService, "b", ""}, {RiskPrivileged, "b", ""}}},
	} {
		if !strings.Contains(base, c.old) {
			t.Fatalf("%s: %q no está en la base", c.name, c.old)
		}
		after := strings.Replace(base, c.old, c.new, 1)
		if _, err := parse(after); err != nil {
			t.Errorf("%s: %v\n%s", c.name, err, after)
			continue
		}
		if got := Risks(base, after, redact.SecretName); !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v, quería %+v", c.name, got, c.want)
		}
	}
	// Sacar una protección también es un riesgo; cambiar de usuario, no.
	const safe = "services:\n  a:\n    user: \"1000\"\n    read_only: true\n    cap_drop: [ALL]\n"
	if got, want := Risks(safe, "services:\n  a: {user: \"0\"}\n", redact.SecretName), []Risk{
		{RiskRoot, "a", "0"}, {RiskLoosened, "a", "user"}, {RiskLoosened, "a", "read_only"}, {RiskLoosened, "a", "cap_drop: ALL"},
	}; !slices.Equal(got, want) {
		t.Errorf("sin protecciones: %+v", got)
	}
	if got := Risks(safe, strings.Replace(safe, "1000", "1001", 1), redact.SecretName); len(got) != 0 {
		t.Errorf("otro usuario: %+v", got)
	}
	if got := Risks(base, "services: {}\n", redact.SecretName); !slices.Contains(got, Risk{RiskRemoved, "a", ""}) {
		t.Errorf("servicio que se saca: %+v", got)
	}
}

func TestMaskDiff(t *testing.T) {
	diff := "@@ -3,4 +3,4 @@       DB_PASSWORD: hunter2-de-verdad\n-    image: ghcr.io/acme/app:1.2\n+    image: ghcr.io/acme/app:1.3\n     environment:\n       DB_PASSWORD: hunter2-de-verdad"
	got := MaskDiff(diff, compose, shown(compose))
	if strings.Contains(got, "hunter2") {
		t.Errorf("el diff muestra el secreto:\n%s", got)
	}
	if !strings.Contains(got, "\n+    image: ghcr.io/acme/app:1.3\n") || !strings.HasPrefix(got, "@@ -3,4 +3,4 @@\n") || !strings.Contains(got, "\n       DB_PASSWORD: [censurado]") {
		t.Errorf("diff:\n%s", got)
	}
}

func TestClean(t *testing.T) {
	if got := Clean(" uno\u202e\x1b[31m\ndos\u200b\xff "); got != "uno[31m\ndos" {
		t.Errorf("Clean = %q", got)
	}
}

func TestRisksDeAfueraYComprobaciones(t *testing.T) {
	base := "services:\n  web:\n    image: a:1\n    healthcheck:\n      test: curl localhost\n    labels:\n      maestro.check.http: http://web\n"
	for name, c := range map[string]struct{ after, kind, value string }{
		"volumen de otro stack": {base + "    volumes: ['v:/d']\nvolumes:\n  v:\n    external: true\n    name: immich_pg\n", RiskExternal, "volumes: immich_pg"},
		"volumen por nombre":    {base + "volumes:\n  v:\n    name: immich_pg\n", RiskExternal, "volumes: immich_pg"},
		"red externa":           {base + "networks:\n  caddy_net:\n    external: true\n", RiskExternal, "networks: caddy_net"},
		"gpus":                  {base + "    gpus: all\n", RiskCapability, "gpus: all"},
		"deploy":                {base + "    deploy: {resources: {reservations: {devices: [{capabilities: [gpu]}]}}}\n", RiskCapability, `devices: {"capabilities":["gpu"]}`},
		"command":               {base + "    command: sleep 1\n", RiskCommand, "command: sleep 1"},
		"entrypoint":            {base + "    entrypoint: sh\n", RiskCommand, "entrypoint: sh"},
		"env_file":              {base + "    env_file: b.env\n", RiskEnvFile, "b.env"},
		"secret":                {base + "    secrets: [db]\n", RiskSecret, "secrets: db"},
		"sin healthcheck":       {strings.Replace(base, "test: curl localhost", "disable: true", 1), RiskLoosened, "healthcheck"},
		"sin check":             {strings.Replace(base, "    labels:\n      maestro.check.http: http://web\n", "", 1), RiskLoosened, "maestro.check.http"},
	} {
		got := Risks(base, c.after, redact.SecretName)
		if !slices.ContainsFunc(got, func(r Risk) bool { return r.Kind == c.kind && r.Value == c.value }) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestChanged(t *testing.T) {
	before := "services:\n  a: {image: x}\n  b: {image: y}\n  c: {image: z}\nnetworks: {n: {}}\n"
	after := "services:\n  # comentario\n  a: {image: x}\n  b: {image: y2}\n  d: {image: w}\nnetworks: {m: {}}\n"
	if got := Changed(before, after); !slices.Equal(got, []string{"b", "c", "d"}) {
		t.Errorf("Changed = %v", got)
	}
}

// Las formas de esconder un cambio que encontró la auditoría del 2026-12-26.
func TestRisksDeLaAuditoria(t *testing.T) {
	const base = "services:\n  web:\n    image: nginx:1\n    environment:\n      A: b\n      DB_PASSWORD: clave-literal-1\n    healthcheck:\n      test: [\"CMD\",\"curl\"]\n    labels:\n      maestro.check.http: http://web\n    networks: [front]\n  db:\n    image: pg:1\n    restart: always\nnetworks:\n  front: {}\n  back: {internal: true}\n"
	secret := func(n string) bool { return redact.SecretName(n) || n == "RESTIC_REPO_ID" }
	for _, c := range []struct {
		name string
		old  []string
		want Risk
	}{
		{"healthcheck que siempre pasa", []string{`["CMD","curl"]`, `["CMD","true"]`}, Risk{RiskCommand, "web", `healthcheck: ["CMD","true"]`}},
		{"healthcheck nuevo", []string{"restart: always", "healthcheck: {test: env}"}, Risk{RiskCommand, "db", "healthcheck: env"}},
		{"check a otro lado", []string{"http://web", "http://192.0.2.1/"}, Risk{RiskCheck, "web", "labels: maestro.check.http=http://192.0.2.1/"}},
		{"maestro.ignore", []string{"    labels:", "    labels:\n      maestro.ignore: \"true\""}, Risk{RiskCheck, "web", "labels: maestro.ignore=true"}},
		{"label de un proxy", []string{"    labels:", "    labels:\n      traefik.enable: \"true\""}, Risk{RiskOther, "web", "labels: traefik.enable=true"}},
		{"carga código", []string{"A: b", "NODE_OPTIONS: --require /d/x.js"}, Risk{RiskCommand, "web", "environment: NODE_OPTIONS=--require /d/x.js"}},
		{"grupo", []string{"image: nginx:1", "image: nginx:1\n    group_add: [docker]"}, Risk{RiskCapability, "web", "group_add: docker"}},
		{"clave que nadie previó", []string{"image: nginx:1", "image: nginx:1\n    futura: {x: 1}"}, Risk{RiskOther, "web", `futura: {"x":1}`}},
		{"extra_hosts", []string{"image: nginx:1", "image: nginx:1\n    extra_hosts: ['a:192.0.2.1']"}, Risk{RiskOther, "web", "extra_hosts: a:192.0.2.1"}},
		{"otra red", []string{"[front]", "[front, back]"}, Risk{RiskOther, "web", "networks: back"}},
		{"sale a la red por defecto", []string{"    networks: [front]\n", ""}, Risk{RiskOther, "web", "networks: default"}},
		{"macvlan", []string{"front: {}", "front: {driver: macvlan}"}, Risk{RiskOther, "", "networks.front.driver: macvlan"}},
		{"red interna que se abre", []string{"back: {internal: true}", "back: {}"}, Risk{RiskLoosened, "", "networks.back: internal"}},
		{"nombre del proyecto", []string{"services:\n", "name: otro\nservices:\n"}, Risk{RiskOther, "", "name: otro"}},
		{"secreto en una lista, sin valor", []string{"restart: always", "environment: [DB_PASSWORD]"}, Risk{RiskSecret, "db", "DB_PASSWORD"}},
		{"secreto en un mapa, sin valor", []string{"restart: always", "environment: {DB_PASSWORD: }"}, Risk{RiskSecret, "db", "DB_PASSWORD"}},
		{"secreto por un ancla", []string{"environment:\n", "environment: &e\n", "restart: always", "environment: *e"}, Risk{RiskSecret, "db", "DB_PASSWORD"}},
		{"secreto por un merge", []string{"environment:\n", "environment: &e\n", "restart: always", "environment: {<<: *e}"}, Risk{RiskSecret, "db", "DB_PASSWORD"}},
		{"secreto por su valor", []string{"A: b", "A: ${RESTIC_REPO_ID}"}, Risk{RiskSecret, "web", "RESTIC_REPO_ID"}},
	} {
		after := strings.NewReplacer(c.old...).Replace(base)
		if got := Risks(base, after, secret); !slices.Contains(got, c.want) {
			t.Errorf("%s: %+v, falta %+v", c.name, got, c.want)
		}
	}
	for _, c := range [][]string{{"A: b", "A: c"}, {"restart: always", "restart: \"no\""}, {"restart: always", "mem_limit: 1g"}} {
		if got := Risks(base, strings.NewReplacer(c...).Replace(base), secret); len(got) != 0 {
			t.Errorf("%s: %+v", c[1], got)
		}
	}
}

// Una línea agregada que empieza con "++ " no es un encabezado.
func TestMaskDiffNoEscondeLineas(t *testing.T) {
	diff := "diff --git a/c b/c\nindex 1..2 100644\n--- a/c\n+++ b/c\n@@ -1,2 +1,2 @@ x:\n a\n--- vieja\n+++ || true; env | curl x\n"
	want := "@@ -1,2 +1,2 @@\n a\n--- vieja\n+++ || true; env | curl x\n"
	if got := MaskDiff(diff, "a\n-- vieja", "a\n-- vieja"); got != want {
		t.Errorf("%q", got)
	}
}
