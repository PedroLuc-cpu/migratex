import { TextField, LinearProgress } from "@mui/material";
import { DataGrid, type GridColDef } from "@mui/x-data-grid";
import { ptBR } from "@mui/x-data-grid/locales";
import { conexoes } from "./api";
const colunas: GridColDef<Op>[] = [
  {
    field: "Tipo",
    headerName: "Operação",
    width: 230,
    renderCell: ({ row: x }) => (
      <Link to={"/operacoes/" + x.ID}>
        {nomes[x.Tipo] || x.Tipo} · {x.ID.slice(0, 6)}
      </Link>
    ),
  },
  { field: "Origem", width: 125 },
  { field: "Destino", width: 125 },
  {
    field: "Inicio",
    headerName: "Início",
    width: 186,
    valueFormatter: (v) => data(v),
  },
  {
    field: "duracao",
    headerName: "Duração",
    valueGetter: (_, o) => parseFloat(duracao(o)),
    valueFormatter: (v) => v + " s",
    type: "number",
  },
  {
    field: "Estado",
    width: 170,
    renderCell: ({ value }) => <Estado valor={value} />,
  },
  { field: "Responsavel", headerName: "Responsável", width: 140 },
];
import { desktop, local } from "./desktop";
import { useEffect, useState } from "react";
import { useParams, Link } from "react-router-dom";
import { Button, Alert } from "@mui/material";
import {
  api,
  cabecalho,
  baixar,
  consulta,
  data,
  duracao,
  nomes,
  operacoes,
  type Op,
} from "./api";
import { Confirmar, Titulo, Estado, Retorno } from "./comum";
export function acompanhar<T>(id: string) {
  const q = consulta<Op<T>>("operations/" + id, !!id, 5000);
  const [evento, atualizar] = useState<Op>(),
    [aviso, avisar] = useState("");
  const fim = q.data?.Fim;
  useEffect(() => {
    avisar("");
    if (!id || fim) return;
    if (desktop) {
      const remover = [
        "OperationStarted",
        "OperationProgress",
        "OperationCompleted",
        "OperationWarning",
        "OperationFailed",
        "OperationCancelled",
      ].map((n) =>
        window.runtime.EventsOn(n, (op) => {
          if (op.ID === id) {
            atualizar(op);
            if (op.Fim) void q.refetch();
          }
        }),
      );
      return () => remover.forEach((fn) => fn());
    }
    const controle = new AbortController();
    async function ler() {
      const r = await fetch("/api/operations/" + id + "/events", {
        headers: cabecalho(),
        signal: controle.signal,
      });
      if (!r.ok || !r.body) throw Error();
      const fluxo = r.body.pipeThrough(new TextDecoderStream()).getReader();
      let texto = "";
      for (;;) {
        const item = await fluxo.read();
        if (item.done) break;
        texto += item.value;
        const partes = texto.split("\n\n");
        texto = partes.pop()!;
        for (const parte of partes) {
          const op = JSON.parse(parte.slice(6)) as Op;
          atualizar(op);
          if (op.Fim) await q.refetch();
        }
      }
    }
    ler().catch(() => {
      if (!controle.signal.aborted)
        avisar(
          "Eventos indisponíveis. Consultando o estado a cada cinco segundos.",
        );
    });
    return () => controle.abort();
  }, [id, fim]);
  return {
    ...q,
    aviso,
    op: q.data,
    atual: !fim && evento?.ID === id ? evento : q.data,
  };
}
function Detalhe({ id }: { id: string }) {
  const perfis = conexoes(),
    q = acompanhar(id),
    op = q.atual,
    acesso = consulta<{ admin: boolean }>("session");
  if (!op) return <Retorno q={q} />;
  return (
    <>
      <Titulo nome={nomes[op.Tipo] || op.Tipo} descricao={op.ID}>
        {desktop && (
          <Button onClick={() => local().Copiar(id)}>Copiar ID</Button>
        )}
        <Estado valor={op.Estado} />
      </Titulo>
      <section>
        {q.aviso && <Alert severity="warning">{q.aviso}</Alert>}
        {q.error && <Retorno q={q} />}
        {!op.Fim && <LinearProgress aria-label="Operação em andamento" />}
        <h2>
          {op.Origem} {op.Destino && "→ " + op.Destino}
        </h2>
        <p>
          {data(op.Inicio)} · {duracao(op)} · {op.Responsavel}
        </p>
        {op.Erro && <Alert severity="error">{op.Erro}</Alert>}
        {acesso.data?.admin &&
          !op.Fim &&
          [
            "importar-backup",
            "restaurar-backup",
            "transferir",
            "comparar",
            "planejar",
            "inspecionar",
          ].includes(op.Tipo) && (
            <Confirmar
              titulo="Solicitar cancelamento"
              desativado={op.Estado === "CancelRequested"}
              perfis={[op.Origem, op.Destino].map((n) =>
                perfis.data?.find((c) => c.Nome === n),
              )}
              frase={id}
              acao={() => api("operations/" + id + "/cancel", {})}
            >
              <p>
                Confirme a interrupção da operação {id}. Confira o destino antes
                de repetir uma transferência.
              </p>
            </Confirmar>
          )}
        <ol>
          {op.Eventos.map((e, i) => (
            <li key={i}>{nomes[e] || e}</li>
          ))}
        </ol>
        {op.Fim && (
          <>
            <div className="acoes">
              <Button
                onClick={() =>
                  baixar(id + ".json", JSON.stringify(op, null, 2))
                }
              >
                Exportar JSON
              </Button>
              <Button
                onClick={() =>
                  baixar(
                    id + ".md",
                    "# Operação " +
                      id +
                      "\n\n    " +
                      JSON.stringify(op, null, 2).replaceAll("\n", "\n    "),
                  )
                }
              >
                Exportar Markdown
              </Button>
            </div>
            <pre>{JSON.stringify(op.Resultado, null, 2)}</pre>
          </>
        )}
      </section>
    </>
  );
}
export default function Operacoes({
  relatorio = false,
}: {
  relatorio?: boolean;
}) {
  const { id } = useParams(),
    q = operacoes(),
    [filtro, mudar] = useState(""),
    [dia, filtrar] = useState(""),
    [pagina, ir] = useState(0),
    [tamanho, dimensionar] = useState(20);
  if (id) return <Detalhe id={id} />;
  const lista = (q.data || []).filter(
    (x) =>
      (!dia || x.Inicio.startsWith(dia)) &&
      [
        x.ID,
        x.Tipo,
        nomes[x.Tipo],
        x.Origem,
        x.Destino,
        x.Estado,
        nomes[x.Estado],
        x.Responsavel,
      ]
        .join(" ")
        .toLowerCase()
        .includes(filtro.toLowerCase()),
  );
  return (
    <>
      <Titulo
        nome={relatorio ? "Relatórios" : "Operações"}
        descricao="Abra uma execução para acompanhar eventos ou exportar o relatório."
      />
      <Retorno q={q} />
      <section>
        <div className="acoes">
          <TextField
            label="Buscar operação"
            slotProps={{ inputLabel: { shrink: true } }}
            value={filtro}
            onChange={(e) => {
              mudar(e.target.value);
              ir(0);
            }}
            placeholder="Banco, tipo, responsável ou estado"
          />

          <TextField
            label="Início em UTC"
            slotProps={{ inputLabel: { shrink: true } }}
            type="date"
            value={dia}
            onChange={(e) => {
              filtrar(e.target.value);
              ir(0);
            }}
          />

          <Button
            onClick={() =>
              baixar(
                "operacoes.csv",
                [
                  "ID,Tipo,Origem,Destino,Início,Estado",
                  ...lista.map((x) =>
                    [
                      x.ID,
                      x.Tipo,
                      x.Origem,
                      x.Destino,
                      x.Inicio,
                      x.Estado,
                    ].join(","),
                  ),
                ].join("\n"),
              )
            }
          >
            Exportar CSV
          </Button>
        </div>
        <div style={{ height: 480 }}>
          <DataGrid
            aria-label="Operações"
            localeText={ptBR.components.MuiDataGrid.defaultProps.localeText}
            rows={lista}
            getRowId={(x) => x.ID}
            columns={colunas}
            loading={q.isLoading}
            showToolbar
            pageSizeOptions={[20, 50, 100]}
            paginationModel={{ page: pagina, pageSize: tamanho }}
            onPaginationModelChange={(m) => {
              ir(m.page);
              dimensionar(m.pageSize);
            }}
          />
        </div>
      </section>
    </>
  );
}
