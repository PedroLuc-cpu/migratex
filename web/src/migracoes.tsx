import { useState } from "react";
import { Button, Alert } from "@mui/material";
import { useNavigate } from "react-router-dom";
import { conexoes, consulta, api, iniciar, nomes } from "./api";
import { Perfil, Titulo, Retorno, Confirmar, Estado } from "./comum";
import { Codigo } from "./explorar";
type Item = {
  Nome: string;
  Versao: string;
  Estado: string;
  Checksum: string;
  ChecksumDown: string;
  Up?: string;
  Down?: string;
};
export default function Migracoes({ admin }: { admin: boolean }) {
  const [id, mudar] = useState(""),
    [nome, digitar] = useState(""),
    [erro, falha] = useState(""),
    [tipo, selecionar] = useState("up"),
    [versao, marcar] = useState("");
  const c = conexoes().data?.find((x) => x.ID === id),
    q = consulta<{ Itens: Item[]; Historico: unknown[]; Aviso: string }>(
      "migrations?id=" + id,
      !!id,
    ),
    ir = useNavigate();
  const alvo =
    tipo === "down"
      ? q.data?.Itens.filter((x) => x.Estado === "applied").at(-1)
      : q.data?.Itens.find(
          (x) => x.Estado === "pending" || x.Estado === "não confirmado",
        );
  const ajustes = !["up", "down"].includes(tipo);
  return (
    <>
      <Titulo
        nome="Migrations"
        descricao="Arquivos do projeto e histórico da conexão selecionada."
      />
      <section>
        <Perfil
          valor={id}
          mudar={(v) => {
            mudar(v);
            marcar("");
          }}
        />
        <Retorno q={q} />
        {admin && (
          <div className="acoes">
            <label>
              Nome da migration
              <input
                placeholder="criar_clientes"
                value={nome}
                onChange={(e) => digitar(e.target.value)}
              />
            </label>
            <Button
              disabled={!nome}
              onClick={async () => {
                try {
                  await api("migrations", { Nome: nome });
                  digitar("");
                  falha("");
                  if (id) q.refetch();
                } catch (e) {
                  falha(String(e));
                }
              }}
            >
              Criar par SQL
            </Button>
          </div>
        )}
        {erro && <Alert severity="error">{erro}</Alert>}
        {q.data && (
          <>
            {q.data.Aviso && <Alert severity="warning">{q.data.Aviso}</Alert>}
            {q.data.Itens.map((x) => (
              <details key={x.Versao}>
                <summary>
                  {x.Versao} · {x.Nome} <Estado valor={x.Estado} />
                </summary>
                <code>SHA-256 {x.Checksum}</code>
                {x.Up && (
                  <>
                    <h3>UP</h3>
                    <Codigo texto={x.Up} />
                    <h3>DOWN</h3>
                    <Codigo texto={x.Down || ""} />
                  </>
                )}
              </details>
            ))}
            <details>
              <summary>Histórico</summary>
              <pre>{JSON.stringify(q.data.Historico || [], null, 2)}</pre>
            </details>
            {admin && (
              <div className="acoes">
                <label>
                  Operação
                  <select
                    value={tipo}
                    onChange={(e) => selecionar(e.target.value)}
                  >
                    <option value="up">Aplicar próxima</option>
                    <option value="down">Reverter última</option>
                    <option value="baseline">Baseline até a versão</option>
                    <option value="repair-applied">Marcar aplicada</option>
                    <option value="repair-pending">Marcar revertida</option>
                  </select>
                </label>
                {ajustes && (
                  <label>
                    Versão
                    <input
                      value={versao}
                      onChange={(e) => marcar(e.target.value)}
                    />
                  </label>
                )}
                <Confirmar
                  titulo={nomes[tipo] || "Reparar"}
                  frase={c?.Nome || ""}
                  desativado={ajustes ? !versao : !alvo}
                  acao={async () =>
                    ir(
                      "/operacoes/" +
                        (await iniciar({
                          Tipo: tipo,
                          Passos: 1,
                          Origem: id,
                          Versao: ajustes ? versao : alvo?.Versao,
                          Plano:
                            tipo === "down"
                              ? alvo?.ChecksumDown
                              : alvo?.Checksum,
                          Confirmacao: c?.Nome,
                        })),
                    )
                  }
                >
                  <Alert severity="warning">
                    {tipo} · {versao} · {c?.Banco}.{" "}
                    {ajustes
                      ? "Confirme que verificou o estado físico. O histórico será alterado sem executar SQL da migration."
                      : "Revise o arquivo antes de confirmar. O script pode excluir dados."}
                  </Alert>
                  {!ajustes && alvo && (
                    <>
                      <h3>
                        {alvo.Versao} · {alvo.Nome}
                      </h3>
                      <Codigo
                        texto={(tipo === "down" ? alvo.Down : alvo.Up) || ""}
                      />
                    </>
                  )}
                </Confirmar>
                <Button
                  onClick={async () => {
                    try {
                      ir(
                        "/operacoes/" +
                          (await iniciar({ Tipo: "validar", Origem: id })),
                      );
                    } catch (e) {
                      falha(String(e));
                    }
                  }}
                >
                  Validar histórico
                </Button>
              </div>
            )}
          </>
        )}
      </section>
    </>
  );
}
