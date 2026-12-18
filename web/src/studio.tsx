import { Runtimes } from "./runtimes";
import { Ambientes } from "./ambientes";
import { Analisador } from "./analisador";
import { useQueryClient } from "@tanstack/react-query";
import { Inspetor } from "./inspetor";
import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  LinearProgress,
  Stack,
  Typography,
  TextField,
  MenuItem,
  Chip,
  Box,
} from "@mui/material";
import { DataGrid, type GridColDef } from "@mui/x-data-grid";
import { ptBR } from "@mui/x-data-grid/locales";
import { useQuery, useMutation } from "@tanstack/react-query";
import { FileUp, FolderOpen, ShieldCheck } from "lucide-react";
import { Link } from "react-router-dom";
import { local, resultado } from "./desktop";
import { consulta, data, type Op } from "./api";
import { Confirmar, Estado, Retorno, Titulo } from "./comum";

type Backup = {
  Nome: string;
  Categoria?: string;
  Gerador?: string;
  VersaoGerador?: string;
  Evidencia?: string;
  Diagnostico?: string;
  Arquivos?: number;
  Formato: string;
  Bytes: number;
  Versao: string;
  SGBD: string;
  SHA256: string;
  Validacao: string;
  Importado: string;
};
type Objeto = {
  Nome: string;
  Tipo: string;
  Esquema: string;
  Colunas: number;
  Indices: number;
  Restricoes: number;
  Bytes: number;
};
type Inventario = { Servidor: string; Objetos: Objeto[]; Parcial: boolean };
const campos: GridColDef<Objeto>[] = [
  { field: "Esquema", headerName: "Schema", width: 145 },
  { field: "Nome", headerName: "Objeto", minWidth: 175, flex: 1 },
  { field: "Tipo", width: 150 },
  { field: "Colunas", type: "number" },
  { field: "Indices", headerName: "Índices", type: "number" },
  { field: "Restricoes", headerName: "Restrições", type: "number" },
  { field: "Bytes", type: "number", width: 120 },
];
const validacao: Record<string, string> = {
  Valid: "Estrutura verificada",
  Invalid: "Inválido",
  Unsupported: "Formato não suportado",
  Warning: "Validação parcial",
  RequiresManualIntervention: "Requer intervenção",
};
function Andamento({ op }: { op: Op }) {
  return (
    <>
      <Stack
        direction="row"
        sx={{ alignItems: "center", gap: 2, flexWrap: "wrap" }}
      >
        <Estado valor={op.Estado} />
        <Link to={"/operacoes/" + op.ID}>Histórico da operação</Link>
      </Stack>
      {!op.Fim && (
        <Box role="status" sx={{ my: 2 }}>
          {op.Eventos.at(-1)}
          <LinearProgress aria-label="Processando backup" />
        </Box>
      )}
      {op.Erro && <Alert severity="error">{op.Erro}</Alert>}
    </>
  );
}
function Catalogo({ id, abrir }: { id: string; abrir?: (o: Objeto) => void }) {
  const q = consulta<Op<Inventario>>("operations/" + id);
  const inv = q.data?.Resultado;
  return (
    <>
      <Retorno q={q} />
      {inv && (
        <>
          <Typography variant="h3" sx={{ mt: 2 }}>
            PostgreSQL {inv.Servidor} · Inventário salvo
          </Typography>
          <p>
            {new Set(inv.Objetos.map((x) => x.Esquema)).size} schemas com
            objetos ·{" "}
            {
              inv.Objetos.filter(
                (x) => x.Tipo === "Tabela" || x.Tipo === "Particionada",
              ).length
            }{" "}
            tabelas · {inv.Objetos.length} objetos listados
          </p>
          {inv.Parcial && (
            <Alert severity="warning">
              Inventário parcial. Exibindo os primeiros 5.000 objetos.
            </Alert>
          )}
          <Box sx={{ height: 440, mt: 2 }}>
            <DataGrid
              aria-label="Objetos restaurados"
              localeText={ptBR.components.MuiDataGrid.defaultProps.localeText}
              rows={inv.Objetos.map((o, id) => ({ ...o, id }))}
              columns={
                abrir
                  ? [
                      {
                        field: "abrir",
                        headerName: "Inspeção",
                        sortable: false,
                        filterable: false,
                        renderCell: ({ row }) => (
                          <Button onClick={() => abrir(row)}>Localizar</Button>
                        ),
                      },
                      ...campos,
                    ]
                  : campos
              }
              showToolbar
              pageSizeOptions={[25, 50, 100]}
              initialState={{
                pagination: { paginationModel: { pageSize: 25 } },
              }}
            />
          </Box>
        </>
      )}
    </>
  );
}
export default function Studio({
  atualizacao = false,
}: {
  atualizacao?: boolean;
}) {
  const [selecionado, selecionar] = useState(""),
    [tentativa, ver] = useState(""),
    [aviso, avisar] = useState("");
  const cache = useQueryClient();
  useEffect(() => {
    const cancelar = [
      "OperationStarted",
      "OperationProgress",
      "OperationWarning",
      "OperationCompleted",
      "OperationFailed",
      "OperationCancelled",
    ].map((nome) =>
      window.runtime.EventsOn(nome, (op) => {
        if (
          op.Tipo !== "validar-backup" &&
          op.Tipo !== "exportar-backup" &&
          op.Tipo !== "executar-backup" &&
          op.Tipo !== "plano-backup" &&
          op.Tipo !== "aprovar-backup" &&
          op.Tipo !== "compatibilidade-backup" &&
          op.Tipo !== "analisar-backup" &&
          !op.Tipo.startsWith("ambiente-")
        )
          return;
        cache.setQueryData<Op[]>(["studio"], (atual) => [
          op,
          ...(atual || []).filter((x) => x.ID !== op.ID),
        ]);
        if (op.Fim) void cache.invalidateQueries({ queryKey: ["studio"] });
      }),
    );
    return () => cancelar.forEach((fn) => fn());
  }, [cache]);
  const lista = useQuery({
    queryKey: ["studio"],
    queryFn: () => resultado<Op[]>(local().ListaStudio()),
    refetchInterval: (q) =>
      q.state.data?.some(
        (x) =>
          !x.Fim &&
          x.Tipo !== "validar-backup" &&
          x.Tipo !== "exportar-backup" &&
          x.Tipo !== "executar-backup" &&
          x.Tipo !== "plano-backup" &&
          x.Tipo !== "aprovar-backup" &&
          x.Tipo !== "compatibilidade-backup" &&
          x.Tipo !== "analisar-backup" &&
          !x.Tipo.startsWith("ambiente-"),
      )
        ? 1500
        : false,
  });
  const itens = lista.data || [],
    fontes = itens.filter((x) => x.Tipo === "importar-backup");
  const fonte = fontes.find((x) => x.ID === selecionado) || fontes[0];
  const historico = itens.filter(
    (x) => x.Tipo === "restaurar-backup" && x.Origem === fonte?.ID,
  );
  const atual = historico.find((x) => x.ID === tentativa) || historico[0];
  const q = consulta<Op<Backup>>("operations/" + fonte?.ID, !!fonte?.Fim);
  const b = fonte?.Fim ? q.data?.Resultado : null;
  const {
    mutate: importar,
    isPending,
    error,
  } = useMutation({
    mutationFn: ({
      pasta,
      arquivo = "",
    }: {
      pasta: boolean;
      arquivo?: string;
    }) => resultado<Op | null>(local().ImportarBackup(pasta, arquivo)),
    onSuccess: async (op) => {
      if (op) {
        selecionar(op.ID);
        ver("");
        avisar("");
        await lista.refetch();
      }
    },
  });
  const ocupado = isPending || itens.some((x) => !x.Fim);
  useEffect(() => {
    window.runtime.OnFileDrop((_x, _y, caminhos) => {
      if (ocupado || caminhos.length !== 1) {
        avisar("Aguarde a operação atual e solte um único backup.");
        return;
      }
      importar({ pasta: false, arquivo: caminhos[0] });
    }, true);
    return () => window.runtime.OnFileDropOff();
  }, [importar, ocupado]);
  return (
    <>
      <Titulo
        nome={
          atualizacao
            ? "PostgreSQL Backup Upgrade Studio"
            : "Database Migration Studio"
        }
        descricao={
          atualizacao
            ? "Analise o backup e prepare ambientes PostgreSQL isolados de origem e destino."
            : "Importe um backup PostgreSQL e explore a estrutura e os registros na restauração isolada."
        }
      />
      <Runtimes itens={itens} ocupado={ocupado} />
      <Box
        component="section"
        sx={{
          "--wails-drop-target": "drop",
          "&.wails-drop-target-active": {
            outline: "2px dashed",
            outlineColor: "primary.main",
          },
        }}
      >
        <Stack
          direction="row"
          sx={{ gap: 1, flexWrap: "wrap", alignItems: "center" }}
        >
          <Button
            startIcon={<FileUp size={16} />}
            variant="contained"
            disabled={ocupado}
            onClick={() => importar({ pasta: false })}
          >
            Importar arquivo
          </Button>
          <Button
            startIcon={<FolderOpen size={16} />}
            disabled={ocupado}
            onClick={() => importar({ pasta: true })}
          >
            Selecionar diretório
          </Button>
          <Typography variant="body2">
            ou solte aqui um dump SQL, custom, tar, diretório do pg_dump ou
            cópia física offline
          </Typography>
        </Stack>
        <p>
          O arquivo permanece no local original. Mantenha-o disponível. A
          verificação de Custom, Tar lógico e Directory requer PostgreSQL 18 no
          modo escolhido.
        </p>
        {(error || aviso) && (
          <Alert severity="error">{error?.message || aviso}</Alert>
        )}
        <Retorno q={lista} />
      </Box>
      {fonte && (
        <section>
          <TextField
            fullWidth
            select
            label="Workspace · backup de origem"
            sx={{ my: 1.5 }}
            value={fonte.ID}
            onChange={(e) => {
              selecionar(e.target.value);
              ver("");
            }}
          >
            {fontes.map((x) => (
              <MenuItem key={x.ID} value={x.ID}>
                {x.Origem} · {data(x.Inicio)} · {x.ID.slice(0, 7)}
              </MenuItem>
            ))}
          </TextField>
          <Andamento op={fonte} />
          <Retorno q={q} />
          {b && (
            <Stack spacing={1.4} sx={{ mt: 2, alignItems: "flex-start" }}>
              <strong>
                {b.SGBD} {b.Versao || "· versão desconhecida"} ·{" "}
                {b.Formato || "Formato desconhecido"} ·{" "}
                {b.Bytes.toLocaleString("pt-BR")} bytes
              </strong>
              <Chip
                label={validacao[b.Validacao] || b.Validacao}
                color={b.Validacao === "Valid" ? "success" : "warning"}
              />
              {b.SHA256 && <code>SHA-256 · {b.SHA256}</code>}
              <Typography variant="body2" sx={{ overflowWrap: "anywhere" }}>
                {b.Nome} · {b.Categoria || "Categoria não registrada"} ·{" "}
                {b.Arquivos ?? "—"} arquivo(s){" "}
                {b.Importado && " · " + data(b.Importado)}
              </Typography>
              <Typography variant="body2">
                Versão de origem · {b.Versao || "Desconhecida"}{" "}
                {b.Evidencia && " · " + b.Evidencia}
              </Typography>
              <Typography variant="body2">
                Gerador indicado · {b.Gerador || "Não identificado"}{" "}
                {b.VersaoGerador || ""}
              </Typography>
              {b.Diagnostico && (
                <Alert severity={b.Validacao === "Valid" ? "info" : "warning"}>
                  {b.Diagnostico}
                </Alert>
              )}
              {atualizacao && fonte.Estado === "Completed" && (
                <Typography variant="caption">
                  Workspace salvo · {fonte.ID} · Execução disponível após
                  aprovação do plano.
                </Typography>
              )}
              {!atualizacao &&
                fonte.Estado === "Completed" &&
                ["Valid", "Warning"].includes(b.Validacao) && (
                  <>
                    <p>
                      Use somente backups confiáveis. O ambiente local ocupa
                      espaço mesmo quando parado.
                    </p>
                    <Confirmar
                      key={fonte.ID}
                      titulo="Restaurar em isolamento"
                      frase={fonte.ID}
                      desativado={ocupado}
                      acao={async () => {
                        const op = await resultado<Op>(
                          local().RestaurarBackup(fonte.ID, fonte.ID),
                        );
                        ver(op.ID);
                        await lista.refetch();
                      }}
                    >
                      <Typography>
                        Origem · {b.Nome} · {b.Formato}
                      </Typography>
                      <Typography>
                        Ambiente · PostgreSQL 18 local com retenção manual
                      </Typography>
                      <Alert severity="warning">
                        Um dump pode executar código. Prossiga apenas se
                        conhecer e confiar na origem. A validação preliminar não
                        garante a restauração.
                      </Alert>
                    </Confirmar>
                  </>
                )}
            </Stack>
          )}
        </section>
      )}
      {atualizacao && fonte?.Estado === "Completed" && (
        <Analisador
          key={fonte.ID}
          id={fonte.ID}
          ocupado={ocupado}
          analises={itens.filter(
            (o) => o.Tipo === "analisar-backup" && o.Origem === fonte.ID,
          )}
        />
      )}
      {atualizacao && b && fonte?.Estado === "Completed" && (
        <Ambientes
          key={fonte.ID}
          id={fonte.ID}
          backup={b}
          ocupado={ocupado}
          itens={itens.filter((o) => o.Origem === fonte.ID)}
        />
      )}
      {!atualizacao && atual && (
        <section>
          <Stack direction="row" spacing={1}>
            <ShieldCheck size={20} />
            <Typography variant="h2">Banco de análise · isolado</Typography>
          </Stack>
          <TextField
            select
            fullWidth
            sx={{ my: 2 }}
            label="Restauração"
            value={atual.ID}
            onChange={(e) => ver(e.target.value)}
          >
            {historico.map((x) => (
              <MenuItem key={x.ID} value={x.ID}>
                {data(x.Inicio)} · {x.ID.slice(0, 7)}
              </MenuItem>
            ))}
          </TextField>
          <Andamento op={atual} />
          {atual.Estado === "Completed" && (
            <>
              <Inspetor
                key={atual.ID}
                id={atual.ID}
                catalogo={(abrir) => <Catalogo id={atual.ID} abrir={abrir} />}
              />
            </>
          )}
        </section>
      )}
    </>
  );
}
