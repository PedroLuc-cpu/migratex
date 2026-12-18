import { test, expect } from "@playwright/test";
import { randomBytes } from "node:crypto";
import { spawn, execFileSync } from "node:child_process";
import { mkdtempSync, cpSync, readdirSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
test.use({ channel: process.env.MX_BROWSER || "chrome" });
test("acesso, conexão, persistência e navegação", async ({ page }) => {
  test.setTimeout(160000);
  page.setDefaultTimeout(12000);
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
      await page.screenshot({
        animations: "disabled",
        path: join(tmpdir(), nome + ".png"),
      });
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
    const dialogo = page.getByRole("dialog").last();
    const botao = (name: string) =>
      page.getByRole("button", { name, exact: true });
    await dialogo.getByText("Salvar conexão").click();
    await expect(
      dialogo.getByText("Informe a senha para este servidor e usuário."),
    ).toBeVisible();
    await page.locator('input[name="Nome"]').fill("Descartar");
    await page.keyboard.press("Escape");
    await botao("Continuar editando").click();
    await expect(page.locator('input[name="Nome"]')).toHaveValue("Descartar");
    await botao("Cancelar").click();
    await botao("Descartar alterações").click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await page.setViewportSize({ width: 860, height: 620 });
    await botao("Nova conexão").click();
    await foto("mxform");
    await botao("Mostrar valor").click();
    await expect(page.locator('input[name="Senha"]')).toHaveAttribute(
      "type",
      "text",
    );
    await botao("Ocultar valor").click();
    await page.setViewportSize({ width: 1280, height: 850 });
    for (const [campo, valor] of Object.entries({
      Nome: "Local",
      Host: "127.0.0.1",
      Porta: "1",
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
    await botao("Editar").click();
    await foto("mxeditar");
    await expect(page.locator('input[name="Senha"]')).toHaveValue("");
    await page.locator('input[name="Descricao"]').fill("Teste local");
    await botao("Salvar conexão").click();
    await expect(dialogo).not.toBeVisible();
    await botao("Testar").click();
    await expect(
      page.getByText(/Não foi possível conectar|Conexão estabelecida/),
    ).toBeVisible({ timeout: 16000 });
    await page.keyboard.press("Control+k");
    await page.getByRole("combobox").fill("transfer");
    await expect(page.getByRole("combobox")).toBeInViewport();
    await foto("mxbusca");
    await page.keyboard.press("ArrowDown");
    await page.keyboard.press("Enter");
    await expect(page.locator("main h1")).toHaveText("Transferências");
    await botao("Ver tabelas").click();
    await expect(page.getByText("Selecione a origem.")).toBeVisible();
    await page.keyboard.press("Control+k");
    await page
      .getByRole("combobox", { name: "Página, conexão ou operação" })
      .fill("zzzz123");
    await expect(page.getByText("Nenhum resultado encontrado")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(dialogo).not.toBeVisible();
    await page.goto(raiz + "#/conexoes");
    await botao("Excluir conexão").click();
    const excluir = dialogo.getByRole("button", { name: "Excluir conexão" });
    await dialogo.getByRole("textbox").fill("local");
    await expect(excluir).toBeDisabled();
    await dialogo.getByRole("textbox").fill("Local");
    await foto("mxexcluir");
    await excluir.click();
    await expect(botao("Editar")).toHaveCount(0);
    await page.goto(raiz + "#/migrations");
    await page.getByLabel("Nome da migration").fill("1_invalida");
    await botao("Criar par SQL").click();
    await expect(page.getByText(/Comece com uma letra/)).toBeVisible();
    if (process.env.MIGRATEX_WEB_E2E === "1") {
      const senha = randomBytes(20).toString("hex");
      const docker = (...args: string[]) =>
        execFileSync("docker", args, {
          encoding: "utf8",
          windowsHide: true,
        }).trim();
      const banco = docker(
        "run",
        "--rm",
        "-d",
        "-e",
        "POSTGRES_PASSWORD=" + senha,
        "-p",
        "127.0.0.1::5432",
        "postgres:17-bookworm",
      );
      try {
        const porta = Number(
          docker("port", banco, "5432/tcp").split(":").at(-1),
        );
        execFileSync(
          resolve(
            "../bin/migrate" + (process.platform === "win32" ? ".exe" : ""),
          ),
          ["init"],
          { cwd: pasta, windowsHide: true },
        );
        await page.getByLabel("Nome da migration").fill("criar_teste");
        await botao("Criar par SQL").click();
        await expect(
          page.getByText("Arquivos UP e DOWN criados."),
        ).toBeVisible();
        const pastaSQL = join(pasta, "migrations");
        const versao = readdirSync(pastaSQL)
          .find((x) => x.endsWith(".up.sql"))!
          .slice(0, 14);
        for (const [sentido, sql] of [
          ["up", "CREATE TABLE ensaio(id int)"],
          ["down", "DROP TABLE ensaio"],
        ])
          writeFileSync(
            join(pastaSQL, versao + "_criar_teste." + sentido + ".sql"),
            sql,
          );
        await expect
          .poll(
            () => {
              try {
                return docker(
                  "exec",
                  banco,
                  "pg_isready",
                  "-h",
                  "127.0.0.1",
                  "-U",
                  "postgres",
                );
              } catch {
                return "";
              }
            },
            { timeout: 20000 },
          )
          .toContain("accepting connections");
        const sql = (comando: string) =>
          docker("exec", banco, "psql", "-U", "postgres", "-Atc", comando);
        const cadastro = await page.request.post(raiz + "api/connections", {
          headers: { Authorization: "Bearer " + token },
          data: {
            Nome: "Laboratorio",
            Usuario: "postgres",
            Banco: "postgres",
            Porta: porta,
            Senha: senha,
            Ambiente: "Desenvolvimento",
            Esquema: "public",
            Papel: "Ambos",
            Host: "127.0.0.1",
            SSL: "disable",
          },
        });
        expect(cadastro.ok()).toBeTruthy();
        await page.reload();
        await login();
        await expect(
          page.getByRole("combobox", { name: "Conexão" }),
        ).toBeVisible();
        async function escolher(nome: string, opcao: string) {
          await page.getByRole("combobox", { name: nome }).click();
          await page.getByRole("option", { name: opcao }).click();
        }
        for (const [i, acao] of [
          "Aplicar migration",
          "Reverter migration",
          "Registrar baseline",
          "Marcar como revertida",
        ].entries()) {
          await page.goto(raiz + "#/migrations");
          await escolher("Conexão", "Laboratorio");
          await expect(page.getByText(/criar_teste/).first()).toBeVisible();
          if (i) await escolher("Operação", acao);
          if (i > 1) await page.getByLabel("Versão").fill(versao);
          await botao(acao).click();
          await dialogo.getByRole("textbox").fill("Laboratorio");
          await dialogo.getByRole("button", { name: acao }).click();
          await expect(page).toHaveURL(/operacoes\//);
          await expect(
            page.getByText("Concluída", { exact: true }).first(),
          ).toBeVisible({ timeout: 13000 });
          expect(sql("SELECT count(*) FROM migratex_schema_migrations")).toBe(
            i % 2 ? "0" : "1",
          );
          expect(sql("SELECT to_regclass('public.ensaio') IS NOT NULL")).toBe(
            i === 0 ? "t" : "f",
          );
        }
        sql(
          "CREATE SCHEMA outro; CREATE TABLE public.itens(id int); CREATE TABLE outro.itens(id int); INSERT INTO public.itens VALUES(42)",
        );
        const segundo = await page.request.post(raiz + "api/connections", {
          headers: { Authorization: "Bearer " + token },
          data: {
            Nome: "Novo",
            Usuario: "postgres",
            Banco: "postgres",
            Porta: porta,
            Senha: senha,
            Ambiente: "Desenvolvimento",
            Esquema: "outro",
            Papel: "Ambos",
            Host: "127.0.0.1",
            SSL: "disable",
          },
        });
        expect(segundo.ok()).toBeTruthy();
        await page.goto(raiz + "#/explorar");
        await escolher("Conexão", "Laboratorio");
        await page
          .getByRole("treeitem", { name: "itens", exact: true })
          .first()
          .click();
        await page.getByRole("tab", { name: "DDL" }).click();
        await expect(page.locator("pre")).toContainText("CREATE TABLE");
        await page.goto(raiz + "#/transferir");
        await escolher("Origem", "Laboratorio");
        await escolher("Destino", "Novo");
        await page.getByLabel("Schema de destino").fill("outro");
        await botao("Ver tabelas").click();
        await page.getByRole("checkbox", { name: /itens/ }).check();
        await botao("Iniciar transferência").click();
        await dialogo.getByRole("textbox").fill("Novo");
        await dialogo
          .getByRole("button", { name: "Iniciar transferência" })
          .click();
        await expect(page).toHaveURL(/operacoes\//);
        await expect(
          page.getByText("Concluída", { exact: true }).first(),
        ).toBeVisible({ timeout: 13000 });
        expect(sql("SELECT id FROM outro.itens")).toBe("42");
        writeFileSync(
          join(pasta, "upgrade.yaml"),
          "servers:\n  Laboratorio: {dsn_env: MX_TESTE, allow_local_plaintext: true}\n  Novo: {dsn_env: MX_TESTE_2, allow_local_plaintext: true}\n",
        );
        await page.goto(raiz + "#/upgrades");
        await escolher("Origem", "Laboratorio");
        await escolher("Destino", "Novo");
        await botao("Analisar e planejar").click();
        await expect(
          page.getByText("Resolva os impedimentos e gere outro plano."),
        ).toBeVisible({ timeout: 15000 });
        await expect(botao("Iniciar atualização")).toHaveCount(0);
        await foto("mxplano");
      } finally {
        docker("rm", "-f", banco);
      }
    }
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
    await expect(
      page.getByText(
        process.env.MIGRATEX_WEB_E2E === "1"
          ? "Atividade recente"
          : "Conecte seu primeiro banco",
      ),
    ).toBeInViewport();
    await foto("mxconsole");
    await page.setViewportSize({ width: 375, height: 800 });
    await foto("mxmobile");
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth))
      .toBe(375);
    expect(erros).toEqual([]);
  } finally {
    servidor.kill();
  }
});
