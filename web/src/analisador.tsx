import { useMemo, useState } from "react";
import {
  Alert,
  Box,
  Button,
  Chip,
  Divider,
  LinearProgress,
  ListItemButton,
  MenuItem,
  Stack,
  TextField,
  Typography,
} from "@mui/material";
import { DataGrid, type GridColDef } from "@mui/x-data-grid";
import { ptBR } from "@mui/x-data-grid/locales";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { local, resultado } from "./desktop";
import { data, type Op } from "./api";
import { Estado, Expansivel, Retorno } from "./comum";
import { Codigo } from "./explorar";

type Entrada = {
  ID: string;
  Nome: string;
  Tipo: string;
  Esquema: string;
  Banco: string;
  Owner: string;
  Definicao: string;
  Origem: string;
  Cobertura: string;
  DumpID: string;
  TipoDado: string;
  Observacao: string;
  Dependencias: string[] | null;
};
type Relatorio = {
  Versao: string;
  Formato: string;
  Data: string;
  Metodo: string;
  Ferramenta: string;
  Bancos: number;
  Confirmados: number;
  Parciais: number;
  NaoSuportados: number;
  Objetos: Entrada[];
  Avisos: { Nivel: string; Mensagem: string }[];
  Fisico: Record<string, string> | null;
};
const faixa = { gap: 1, flexWrap: "wrap", alignItems: "center" };
const rotulos: Record<string, string> = {
  Confirmed: "Confirmado",
  Partial: "Parcial",
  RequiresRestore: "Exige restauração",
  Unsupported: "Sem suporte",
};
function Filtro({
  nome,
  valor,
  opcoes,
  mudar,
}: {
  nome: string;
  valor: string;
  opcoes: string[];
  mudar: (v: string) => void;
}) {
  return (
    <TextField
      select
      label={nome}
      value={valor}
      onChange={(e) => mudar(e.target.value)}
      sx={{ minWidth: 155 }}
    >
      <MenuItem value="">Todos</MenuItem>
      {opcoes.map((o) => (
        <MenuItem key={o} value={o}>
          {nome === "Schema" || nome === "Tipo" ? o : rotulos[o] || o}
        </MenuItem>
      ))}
    </TextField>
  );
}
function RelatorioBackup({ r }: { r: Relatorio }) {
  const [tipo, filtrar] = useState(""),
    [esquema, delimitar] = useState<string>(),
    [banco, trocar] = useState<string>(),
    [cobertura, classificar] = useState(""),
    [nivel, graduar] = useState(""),
    [busca, buscar] = useState(""),
    [item, abrir] = useState<Entrada>();
  const grupos = useMemo(() => {
    const mapa = new Map<string, Map<string, Set<string>>>();
    for (const o of r.Objetos) {
      const schemas = mapa.get(o.Banco) || new Map<string, Set<string>>();
      const tipos = schemas.get(o.Esquema) || new Set<string>();
      tipos.add(o.Tipo);
      schemas.set(o.Esquema, tipos);
      mapa.set(o.Banco, schemas);
    }
    return mapa;
  }, [r]);
  const opcoes = (campo: keyof Entrada) =>
    Array.from(
      new Set(r.Objetos.map((o) => String(o[campo])).filter(Boolean)),
    ).sort();
  const linhas = useMemo(
    () =>
      r.Objetos.filter(
        (o) =>
          (banco === undefined || banco === o.Banco) &&
          (!tipo || tipo === o.Tipo) &&
          (esquema === undefined || esquema === o.Esquema) &&
          (!cobertura || o.Cobertura === cobertura) &&
          o.Nome.toLowerCase().includes(busca.toLowerCase()),
      ),
    [r, tipo, esquema, cobertura, banco, busca],
  );
  const colunas: GridColDef<Entrada>[] = [
    {
      field: "Nome",
      flex: 1,
      minWidth: 180,
      renderCell: ({ row }) => (
        <Button
          sx={{
            justifyContent: "start",
            maxWidth: "100%",
            textTransform: "none",
          }}
          onClick={() => abrir(row)}
        >
          <Typography noWrap>{row.Nome}</Typography>
        </Button>
      ),
    },
    { field: "Tipo", width: 145 },
    { field: "Esquema", headerName: "Schema" },
    { field: "Banco" },
    {
      field: "Cobertura",
      width: 115,
      renderCell: ({ value }) => rotulos[value] || value,
    },
  ];
  return (
    <Stack spacing={2}>
      <Typography variant="h3">Inventário do backup</Typography>
      <Typography variant="body2">
        Analyzer {r.Versao} · {data(r.Data)} · {r.Formato} · {r.Metodo} ·{" "}
        {r.Ferramenta || "Leitura local"}
      </Typography>
      <Stack direction="row" sx={faixa}>
        {[
          r.Bancos + " bancos identificados",
          r.Objetos.length + " entradas",
          r.Confirmados + " confirmadas",
          r.Parciais + " parciais",
          r.NaoSuportados + " construções sem suporte",
        ].map((v) => (
          <Chip key={v} label={v} />
        ))}
      </Stack>
      {r.Fisico && (
        <Box>
          {Object.entries(r.Fisico).map(([k, v]) => (
            <Typography key={k}>
              {k} · {v}
            </Typography>
          ))}
        </Box>
      )}
      {banco !== undefined && (
        <Chip
          label={
            (banco || "Global ou banco não informado") +
            " / " +
            (esquema ?? "Todos os schemas")
          }
          onDelete={() => {
            trocar(undefined);
            delimitar(undefined);
          }}
        />
      )}
      <Stack direction="row" sx={faixa}>
        <TextField
          label="Nome do objeto"
          value={busca}
          onChange={(e) => buscar(e.target.value)}
        />
        <Filtro
          nome="Tipo"
          valor={tipo}
          mudar={filtrar}
          opcoes={opcoes("Tipo")}
        />
        <Filtro
          nome="Schema"
          valor={esquema ?? ""}
          mudar={(v) => delimitar(v || undefined)}
          opcoes={opcoes("Esquema")}
        />
        <Filtro
          nome="Cobertura"
          valor={cobertura}
          mudar={classificar}
          opcoes={opcoes("Cobertura")}
        />
        <Button
          onClick={() => {
            trocar(undefined);
            delimitar(undefined);
            filtrar("");
            buscar("");
            classificar("");
          }}
        >
          Limpar filtros
        </Button>
      </Stack>
      <Box
        sx={{
          display: "grid",
          gridTemplateColumns: { xs: "1fr", md: "230px minmax(0,1fr)" },
          gap: 2,
        }}
      >
        <Box
          sx={{ maxHeight: 425, overflow: "auto", overflowWrap: "anywhere" }}
        >
          {Array.from(grupos, ([db, schemas]) => (
            <Expansivel key={db} titulo={db || "Global ou banco não informado"}>
              {Array.from(schemas, ([schema, tipos]) => (
                <Expansivel
                  key={schema}
                  titulo={schema || "Sem schema informado"}
                >
                  {Array.from(tipos, (t) => (
                    <ListItemButton
                      key={t}
                      selected={
                        banco === db && esquema === schema && tipo === t
                      }
                      onClick={() => {
                        trocar(db);
                        delimitar(schema);
                        filtrar(t);
                      }}
                    >
                      {t}
                    </ListItemButton>
                  ))}
                </Expansivel>
              ))}
            </Expansivel>
          ))}
        </Box>
        <Box sx={{ height: 425, minWidth: 0 }}>
          <DataGrid
            aria-label="Objetos do backup"
            rows={linhas}
            getRowId={(o) => o.ID}
            columns={colunas}
            density="compact"
            localeText={ptBR.components.MuiDataGrid.defaultProps.localeText}
            onRowClick={({ row }) => abrir(row)}
            pageSizeOptions={[25, 50, 100]}
            initialState={{ pagination: { paginationModel: { pageSize: 25 } } }}
          />
        </Box>
      </Box>
      {item && (
        <Stack spacing={1} sx={{ overflowWrap: "anywhere" }}>
          <Typography variant="h3">
            {item.Tipo} · {item.Nome}
          </Typography>
          <Typography>
            Banco · {item.Banco || "Não informado"} | Schema ·{" "}
            {item.Esquema || "Não informado"} | Proprietário ·{" "}
            {item.Owner || "Não informado"}
          </Typography>
          <Typography>
            {item.Origem} · {rotulos[item.Cobertura] || item.Cobertura} · ID{" "}
            {item.ID}
            {item.DumpID && " · TOC " + item.DumpID}
          </Typography>
          {item.TipoDado && (
            <Typography>Tipo de dado · {item.TipoDado}</Typography>
          )}
          {item.Observacao && (
            <Alert severity="warning">{item.Observacao}</Alert>
          )}
          {item.Definicao ? (
            <Codigo texto={item.Definicao} />
          ) : (
            <Typography>
              Definição indisponível ou omitida por segurança.
            </Typography>
          )}
          <Stack direction="row" sx={faixa}>
            <Typography>Dependências</Typography>
            {item.Dependencias?.length
              ? item.Dependencias.map((id, i) => {
                  const alvo = r.Objetos[Number(id) - 1];
                  return alvo ? (
                    <Button key={i} onClick={() => abrir(alvo)}>
                      {alvo.Tipo} · {alvo.Nome}
                    </Button>
                  ) : (
                    <Chip key={i} label={id} />
                  );
                })
              : "Não identificadas"}
          </Stack>
        </Stack>
      )}
      <Divider />
      <Stack direction="row" sx={faixa}>
        <Typography variant="h3">Avisos e limitações</Typography>
        <Filtro
          nome="Severidade"
          valor={nivel}
          mudar={graduar}
          opcoes={Array.from(new Set(r.Avisos.map((a) => a.Nivel)))}
        />
      </Stack>
      {r.Avisos.filter((a) => !nivel || a.Nivel === nivel).map((a) => (
        <Alert
          key={a.Mensagem}
          severity={
            a.Nivel === "Erro"
              ? "error"
              : a.Nivel === "Aviso"
                ? "warning"
                : "info"
          }
        >
          {rotulos[a.Nivel] || a.Nivel} · {a.Mensagem}
        </Alert>
      ))}
    </Stack>
  );
}
export function Analisador({
  id,
  ocupado,
  analises,
}: {
  id: string;
  ocupado: boolean;
  analises: Op[];
}) {
  const [selecionado, ver] = useState(""),
    [limite, limitar] = useState(20000);
  const op = analises.find((o) => o.ID === selecionado) || analises[0];
  const cache = useQueryClient();
  const iniciar = useMutation({
    mutationFn: () =>
      resultado<Op>(local().AnalisarBackup(id, { Objetos: limite })),
    onSuccess: async (op) => {
      ver(op.ID);
      await cache.invalidateQueries({ queryKey: ["studio"] });
    },
  });
  const cancelar = useMutation({
    mutationFn: () => resultado(local().Cancelar(op.ID)),
  });
  const q = useQuery({
    queryKey: ["inventario-backup", op?.ID],
    queryFn: () => resultado<Relatorio>(local().InventarioBackup(op.ID)),
    enabled: op?.Estado === "Completed",
    gcTime: 0,
    retry: false,
  });
  return (
    <Box component="section">
      <Stack spacing={2}>
        <Stack direction="row" sx={faixa}>
          <Typography variant="h2">Backup Analyzer</Typography>
          <TextField
            select
            label="Limite de entradas"
            value={limite}
            sx={{ minWidth: 180 }}
            onChange={(e) => limitar(Number(e.target.value))}
          >
            {[1000, 5000, 20000, 50000].map((n) => (
              <MenuItem value={n} key={n}>
                {n.toLocaleString("pt-BR")}
              </MenuItem>
            ))}
          </TextField>
          <Button
            variant="contained"
            disabled={ocupado || iniciar.isPending}
            onClick={() => iniciar.mutate()}
          >
            Analisar Backup
          </Button>
        </Stack>
        {(iniciar.error || cancelar.error) && (
          <Alert severity="error">
            {String(iniciar.error || cancelar.error)}
          </Alert>
        )}
        {op && (
          <>
            <TextField
              select
              label="Histórico de análises"
              value={op.ID}
              onChange={(e) => ver(e.target.value)}
            >
              {analises.map((x) => (
                <MenuItem key={x.ID} value={x.ID}>
                  {data(x.Inicio)} · {x.ID.slice(0, 8)}
                </MenuItem>
              ))}
            </TextField>
            <Stack direction="row" sx={faixa}>
              <Estado valor={op.Estado} />
              {op.Fim ? (
                data(op.Fim)
              ) : (
                <Button
                  disabled={cancelar.isPending}
                  onClick={() => cancelar.mutate()}
                >
                  Cancelar análise
                </Button>
              )}
            </Stack>
            {!op.Fim && (
              <Box role="status">
                <LinearProgress />
                {op.Eventos.slice(-3).map((v, i) => (
                  <Typography key={i}>{v}</Typography>
                ))}
              </Box>
            )}
            {op.Erro && <Alert severity="error">{op.Erro}</Alert>}
            {op.Estado === "Completed" && (
              <>
                <Retorno q={q} />
                {q.data && <RelatorioBackup key={op.ID} r={q.data} />}
              </>
            )}
          </>
        )}
      </Stack>
    </Box>
  );
}
