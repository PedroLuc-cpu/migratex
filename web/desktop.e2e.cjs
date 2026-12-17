const { spawn } = require("node:child_process");
const {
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
async function sessao(esperado) {
  const resultado = join(pasta, "resultado.txt");
  if (existsSync(resultado)) unlinkSync(resultado);
  const processo = spawn(exe, [], {
    windowsHide: true,
    cwd: pasta,
    env: { ...process.env, LOCALAPPDATA: pasta, APPDATA: pasta },
  });
  const prazo = setTimeout(() => processo.kill(), 50000);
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
