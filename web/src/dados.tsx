import { useState } from "react";
import { Button, Alert } from "@mui/material";
import { Link, useNavigate } from "react-router-dom";
import { Perfil, Confirmar, Titulo, Retorno } from "./comum";
import { conexoes, iniciar } from "./api";
import { acompanhar } from "./operacoes";
import { ddl, type Objeto } from "./explorar";
type Diferenca = {
  Nome: string;
  Origem?: Objeto;
  Destino?: Objeto;
  Estado: string;
  Passos: string[];
};
type Comparacao = {
  Objetos: Diferenca[];
  Assinatura: string;
  Passos: string[];
};
export default function Dados({
  admin,
  transferencia,
}: {
  admin: boolean;
  transferencia: boolean;
}) {
  const [p, set] = useState({
      Origem: "",
      Destino: "",
      EsquemaOrigem: "public",
      EsquemaDestino: "public",
    }),
    [id, salvar] = useState(""),
    [tabelas, selecionar] = useState<string[]>([]),
    [erro, falha] = useState(""),
    [filtro, buscar] = useState("");
  function campo(k: keyof typeof p, v: string) {
    set({ ...p, [k]: v });
    salvar("");
    selecionar([]);
  }
  const q = acompanhar<Comparacao>(id),
    op = q.op,
    v = op?.Resultado,
    ir = useNavigate(),
    destino = conexoes().data?.find((c) => c.ID === p.Destino)?.Nome || "";
  const lista =
    v?.Objetos.filter(
      (d) =>
        (!transferencia || d.Origem?.Tipo === "Tabela") &&
        d.Nome.toLowerCase().includes(filtro.toLowerCase()),
    ) || [];
  return (
    <>
      <Titulo
        nome={transferencia ? "Transferências" : "Comparar schemas"}
        descricao={
          transferencia
            ? "COPY em uma transação, na ordem de seleção. Apenas tabelas equivalentes com destino vazio."
            : "Compare os objetos e revise as alterações antes de aplicar."
        }
      />
      <section>
        <div className="dupla">
          {(["Origem", "Destino"] as const).map((k) => (
            <div key={k}>
              <Perfil rotulo={k} valor={p[k]} mudar={(v) => campo(k, v)} />
              <label>
                Schema
                <input
                  value={p[`Esquema${k}`]}
                  onChange={(e) => campo(`Esquema${k}`, e.target.value)}
                />
              </label>
            </div>
          ))}
        </div>
        <div className="acoes">
          <Button
            variant="contained"
            disabled={
              !admin || !p.Origem || !p.Destino || p.Origem === p.Destino
            }
            onClick={async () => {
              try {
                falha("");
                selecionar([]);
                salvar(await iniciar({ ...p, Tipo: "comparar" }));
              } catch (e) {
                falha(String(e));
              }
            }}
          >
            {transferencia ? "Ver tabelas" : "Comparar"}
          </Button>
          {id && <Link to={"/operacoes/" + id}>Ver operação</Link>}
        </div>
        <Retorno q={q} />
        {(erro || op?.Erro) && (
          <Alert severity="error">{erro || op?.Erro}</Alert>
        )}
      </section>
      {v && (
        <section>
          <label>
            Filtrar objetos
            <input value={filtro} onChange={(e) => buscar(e.target.value)} />
          </label>
          <p>
            {lista.length} objetos · exibição limitada a 200 resultados por
            filtro
          </p>
          {lista.slice(0, 200).map((d) =>
            transferencia && d.Origem ? (
              <label key={d.Nome} className="linha">
                <span>
                  <input
                    type="checkbox"
                    disabled={d.Estado !== "Igual"}
                    checked={tabelas.includes(d.Origem.Nome)}
                    onChange={(e) =>
                      selecionar(
                        e.target.checked
                          ? [...tabelas, d.Origem!.Nome]
                          : tabelas.filter((t) => t !== d.Origem!.Nome),
                      )
                    }
                  />
                  {d.Nome}
                </span>
                {d.Estado} ·{" "}
                {d.Origem.Linhas < 0
                  ? "Sem estimativa"
                  : d.Origem.Linhas + " linhas estimadas"}{" "}
                · {d.Origem.Bytes} bytes
              </label>
            ) : (
              <details key={d.Nome}>
                <summary>
                  {d.Nome} · {d.Estado}
                </summary>
                <div className="dupla">
                  {[d.Origem, d.Destino].map((o, i) => (
                    <pre key={i}>
                      {o
                        ? [ddl(o), ...(o.Indices || [])].join("\n")
                        : "Ausente"}
                    </pre>
                  ))}
                </div>
              </details>
            ),
          )}
          {!transferencia && (
            <>
              <h2>Plano de alterações</h2>
              <p>
                Apenas colunas simples opcionais. Outros objetos exigem revisão
                manual.
              </p>
              <pre>{v.Passos.join("\n") || "Sem alterações automáticas."}</pre>
            </>
          )}
          <Confirmar
            desativado={
              !admin || !(transferencia ? tabelas.length : v.Passos.length)
            }
            titulo={transferencia ? "Transferir dados" : "Aplicar adições"}
            frase={destino}
            acao={async () =>
              ir(
                "/operacoes/" +
                  (await iniciar({
                    ...p,
                    Tipo: transferencia ? "transferir" : "aplicar",
                    Tabelas: tabelas,
                    Plano: v.Assinatura,
                    Confirmacao: destino,
                  })),
              )
            }
          >
            <p>
              Confirme o backup e a janela de manutenção. Esta ação bloqueia
              tabelas do destino.
            </p>
            <pre>{(transferencia ? tabelas : v.Passos).join("\n")}</pre>
          </Confirmar>
        </section>
      )}
    </>
  );
}
