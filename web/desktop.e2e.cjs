const { spawn } = require("node:child_process");
const {
  writeFileSync,
  mkdtempSync,
  readFileSync,
  existsSync,
  unlinkSync,
} = require("node:fs");
const { resolve, join } = require("node:path");
const { tmpdir } = require("node:os");
const { once } = require("node:events");
const assert = require("node:assert/strict");
const pasta = mkdtempSync(join(tmpdir(), "mx-window-"));
const exe = resolve("../bin/mx-ensaio.exe");
if (process.env.MIGRATEX_STUDIO_E2E === "1")
  writeFileSync(
    join(pasta, "exemplo.sql"),
    "--\n-- PostgreSQL database dump\n--\nCREATE TABLE clientes_ensaio(id int primary key); " +
      (process.env.MIGRATEX_OIDS_E2E === "1"
        ? "DO $$ BEGIN IF current_setting('server_version_num')::int < 120000 THEN EXECUTE 'ALTER TABLE clientes_ensaio SET WITH OIDS'; END IF; END $$;\n"
        : "") +
      "INSERT INTO clientes_ensaio VALUES (742819);\n-- PostgreSQL database dump complete\n",
  );
async function sessao(esperado) {
  const resultado = join(pasta, "resultado.txt");
  if (existsSync(resultado)) unlinkSync(resultado);
  const processo = spawn(exe, [], {
    windowsHide: true,
    cwd: pasta,
    env: {
      ...process.env,
      LOCALAPPDATA: pasta,
      APPDATA: pasta,
      WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS:
        "--disable-background-timer-throttling --disable-renderer-backgrounding",
    },
  });
  const prazo = setTimeout(() => processo.kill(), 620000);
  const [codigo] = await once(processo, "exit");
  clearTimeout(prazo);
  assert.equal(codigo, 0);
  assert.equal(readFileSync(resultado, "utf8"), esperado);
  assert(existsSync(join(pasta, "MigrateX", "Projeto", "migratex.yaml")));
  console.log("WebView2 · " + esperado + " · OK");
}
sessao("criou")
  .then(() => sessao("persistiu"))
  .catch((e) => {
    console.error(e);
    process.exitCode = 1;
  });
