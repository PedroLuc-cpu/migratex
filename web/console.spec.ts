import { test, expect } from "@playwright/test";
import { randomBytes } from "node:crypto";
import { spawn } from "node:child_process";
import { mkdtempSync, cpSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
test.use({ channel: process.env.MX_BROWSER || "chrome" });
test("acesso, conexão, persistência e navegação", async ({ page }) => {
  const pasta = mkdtempSync(join(tmpdir(), "mx-e2e-"));
  cpSync("dist", join(pasta, "web/dist"), { recursive: true });
  const token = randomBytes(32).toString("hex");
  const servidor = spawn(
    resolve("../bin/server" + (process.platform === "win32" ? ".exe" : "")),
    [],
    {
      cwd: pasta,
      windowsHide: true,
      env: {
        ...process.env,
        MIGRATEX_ADMIN_TOKEN: token,
        MIGRATEX_READ_TOKEN: "",
        MIGRATEX_KEY: randomBytes(32).toString("hex"),
      },
    },
  );
  const erros: string[] = [];
  page.on("pageerror", (e) => erros.push(e.message));
  const raiz = "http://127.0.0.1:8790/";
  async function login() {
    await page.getByLabel("Token de acesso").fill(token);
    await page.getByRole("button", { name: "Entrar" }).click();
  }
  async function foto(nome: string) {
    if (process.env.MX_SHOTS)
      await page.screenshot({ path: join(tmpdir(), nome + ".png") });
  }
  try {
    await expect
      .poll(async () => {
        if (servidor.exitCode !== null) throw Error("Porta ocupada");
        return fetch(raiz)
          .then((r) => r.status)
          .catch(() => 0);
      })
      .toBe(200);
    await page.goto(raiz);
    await foto("mxlogin");
    await login();
    await expect(page.getByText("Conecte seu primeiro banco")).toBeVisible();
    await page.getByText("Abrir conexões").click();
    await page.getByText("Nova conexão").click();
    for (const [campo, valor] of Object.entries({
      Nome: "Local",
      Host: "127.0.0.1",
      Usuario: "teste",
      Banco: "isolado",
      Senha: "segredo-teste",
    })) {
      await page.locator('input[name="' + campo + '"]').fill(valor);
    }
    await page.getByText("Salvar conexão").click();
    await expect(page.getByText("Não testada", { exact: true })).toBeVisible();
    await page.reload();
    await login();
    await expect(page.getByText("Não testada", { exact: true })).toBeVisible();
    expect(
      await page.evaluate(() => JSON.stringify(localStorage)),
    ).not.toContain(token);
    await page.getByText("Alternar tema", { exact: true }).count();
    await page.getByTitle("Alternar tema").click();
    for (const rota of [
      "explorar",
      "migrations",
      "comparar",
      "transferir",
      "upgrades",
      "operacoes",
      "relatorios",
      "ajustes",
      "",
    ]) {
      await page.goto(raiz + "#/" + rota);
      await expect(page.locator("main h1")).toBeVisible();
    }
    await foto("mxconsole");
    await page.setViewportSize({ width: 375, height: 800 });
    await foto("mxmobile");
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth),
    ).toBe(375);
    expect(erros).toEqual([]);
  } finally {
    servidor.kill();
  }
});
