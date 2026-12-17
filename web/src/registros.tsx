import { useState, useEffect, useRef } from "react";
import {
  Alert,
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  MenuItem,
  Stack,
  TextField,
  Typography,
} from "@mui/material";
import {
  DataGrid,
  type GridColDef,
  type GridSortModel,
} from "@mui/x-data-grid";
import { ptBR } from "@mui/x-data-grid/locales";
import type { Ler, Coluna } from "./inspetor";
type Filtro = { Coluna: string; Operador: string; Valor: string };
type Pagina = {
  Linhas: (string | null)[][];
  Cursor: string[] | null;
  Mais: boolean;
  Posicional: boolean;
};
type Parametros = {
  Limite: number;
  Tempo: number;
  Filtros: Filtro[];
  Ordem: string;
  Desc: boolean;
};
const inicial: Parametros = {
  Limite: 25,
  Tempo: 20,
  Filtros: [],
  Ordem: "",
  Desc: false,
};
const operadores = [
  "=",
  "<>",
  "<",
  "<=",
  ">",
  ">=",
  "CONTAINS",
  "IS NULL",
  "IS NOT NULL",
];
export function Dados({
  colunas,
  ler,
  objeto,
  ocupado,
}: {
  colunas: Coluna[];
  ler: Ler;
  objeto: string;
  ocupado: boolean;
}) {
  const [p, definir] = useState(inicial),
    [formulario, editar] = useState(inicial),
    [pagina, mostrar] = useState<Pagina>(),
    [cursores, guardar] = useState<string[][]>([[]]),
    [ms, medir] = useState(0);
  const [campo, exibir] = useState<{
    texto: string;
    Campo: string;
    Linha: string;
    Inicio: number;
  }>();
  const iniciado = useRef(false);
  async function carregar(p: Parametros, historico: string[][] = [[]]) {
    const inicio = performance.now();
    try {
      const v = await ler<Pagina>("dados", {
        ...p,
        Objeto: objeto,
        Classe: "pg_class",
        Cursor: historico.at(-1),
        Inicio:
          historico.length > 1 && pagina?.Posicional
            ? (historico.length - 1) * p.Limite
            : 0,
      });
      guardar(historico);
      mostrar(v);
      definir(p);
      medir(Math.round(performance.now() - inicio));
    } catch {
      mostrar(undefined);
    }
  }
  useEffect(() => {
    if (!iniciado.current) {
      iniciado.current = true;
      void carregar(inicial);
    }
  }, []);
  async function trecho(Campo: string, Linha: string, Inicio: number) {
    try {
      const texto = await ler<string>("campo", {
        Objeto: objeto,
        Classe: "pg_class",
        Campo,
        Linha,
        Inicio,
        Limite: 1,
        Tempo: p.Tempo,
      });
      exibir({ Campo, Linha, Inicio, texto });
    } catch {
      exibir(undefined);
    }
  }
  const colDefs: GridColDef[] = colunas.map((c, i) => ({
    field: String(i),
    headerName: (c.PK ? "PK · " : "") + c.Nome,
    description: c.Tipo,
    width: 180,
    sortable: c.Legivel && c.Tipo !== "bytea",
    renderCell: ({ value, row }) => {
      if (value === null)
        return (
          <Typography variant="caption" color="text.secondary">
            NULL
          </Typography>
        );
      const v = String(value);
      if (
        Array.from(v).length > 256 ||
        ["json", "jsonb"].includes(c.Tipo) ||
        v.length > 40
      )
        return (
          <Button
            disabled={ocupado}
            sx={{
              textTransform: "none",
              display: "block",
              overflow: "hidden",
              textOverflow: "ellipsis",
              whiteSpace: "nowrap",
            }}
            onClick={() => trecho(c.Nome, row.id, 0)}
          >
            {v.slice(0, 256)}
            {Array.from(v).length > 256 ? "…" : ""}
          </Button>
        );
      return v;
    },
  }));
  const legiveis = colunas.filter((c) => c.Legivel);
  function filtro(i: number, v: Partial<Filtro>) {
    editar({
      ...formulario,
      Filtros: formulario.Filtros.map((f, j) => (i === j ? { ...f, ...v } : f)),
    });
  }
  function ordenar(modelo: GridSortModel) {
    if (ocupado) return;
    const item = modelo[0];
    void carregar({
      ...p,
      Ordem: item ? colunas[Number(item.field)].Nome : "",
      Desc: item?.sort === "desc",
    });
  }
  const ordem = colunas.findIndex((c) => c.Nome === p.Ordem);
  return (
    <Stack spacing={1}>
      {!colunas.some((c) => c.PK > 0) && (
        <Alert severity="warning">
          Sem chave primária. A posição física pode mudar após manutenção.
        </Alert>
      )}
      <Box
        component="form"
        onSubmit={(e) => {
          e.preventDefault();
          void carregar(formulario);
        }}
      >
        {formulario.Filtros.map((f, i) => (
          <Stack
            key={i}
            direction="row"
            sx={{ gap: 1, mb: 1, flexWrap: "wrap" }}
          >
            <TextField
              select
              label="Coluna"
              value={f.Coluna}
              onChange={(e) => filtro(i, { Coluna: e.target.value })}
            >
              {legiveis.map((c) => (
                <MenuItem key={c.Nome} value={c.Nome}>
                  {c.Nome}
                </MenuItem>
              ))}
            </TextField>
            <TextField
              select
              label="Operador"
              value={f.Operador}
              onChange={(e) => filtro(i, { Operador: e.target.value })}
            >
              {operadores.map((o) => (
                <MenuItem key={o} value={o}>
                  {o === "CONTAINS" ? "Contém" : o}
                </MenuItem>
              ))}
            </TextField>
            {!f.Operador.includes("NULL") && (
              <TextField
                label="Valor"
                value={f.Valor}
                onChange={(e) => filtro(i, { Valor: e.target.value })}
              />
            )}
            <Button
              onClick={() =>
                editar({
                  ...formulario,
                  Filtros: formulario.Filtros.filter((_, j) => j !== i),
                })
              }
            >
              Retirar
            </Button>
          </Stack>
        ))}
        <Stack direction="row" sx={{ gap: 1, flexWrap: "wrap" }}>
          <Button
            disabled={!legiveis.length || formulario.Filtros.length >= 12}
            onClick={() =>
              editar({
                ...formulario,
                Filtros: [
                  ...formulario.Filtros,
                  { Coluna: legiveis[0].Nome, Operador: "=", Valor: "" },
                ],
              })
            }
          >
            + Filtro
          </Button>
          <TextField
            select
            label="Linhas"
            sx={{ width: 90 }}
            value={formulario.Limite}
            onChange={(e) =>
              editar({ ...formulario, Limite: Number(e.target.value) })
            }
          >
            {[1, 5, 10, 25, 50, 100].map((n) => (
              <MenuItem key={n} value={n}>
                {n}
              </MenuItem>
            ))}
          </TextField>
          <TextField
            type="number"
            required
            sx={{ width: 110 }}
            label="Tempo (s)"
            slotProps={{ htmlInput: { min: 1, max: 60 } }}
            value={formulario.Tempo}
            onChange={(e) =>
              editar({ ...formulario, Tempo: Number(e.target.value) })
            }
          />
          <Button type="submit" disabled={ocupado} variant="contained">
            Consultar
          </Button>
        </Stack>
      </Box>
      {pagina && (
        <>
          <Box sx={{ height: 345 }}>
            <DataGrid
              aria-label="Registros restaurados"
              localeText={ptBR.components.MuiDataGrid.defaultProps.localeText}
              columns={colDefs}
              rows={pagina.Linhas.map(([id, ...v]) => ({ ...v, id }))}
              sortingMode="server"
              sortModel={
                ordem < 0
                  ? []
                  : [{ field: String(ordem), sort: p.Desc ? "desc" : "asc" }]
              }
              onSortModelChange={ordenar}
              disableColumnFilter
              disableRowSelectionOnClick
              hideFooter
              density="compact"
            />
          </Box>
          <Typography variant="caption">
            {pagina.Linhas.length} registros · {ms} ms ·{" "}
            {pagina.Posicional
              ? "Posicional, até 10.000 de deslocamento"
              : "Cursor por chave"}{" "}
            · Página {cursores.length}
          </Typography>
          <Stack direction="row">
            <Button
              disabled={ocupado || cursores.length <= 1}
              onClick={() => carregar(p, cursores.slice(0, -1))}
            >
              Anterior
            </Button>
            <Button
              disabled={
                ocupado ||
                !pagina.Mais ||
                (pagina.Posicional && cursores.length * p.Limite > 10000)
              }
              onClick={() => carregar(p, [...cursores, pagina.Cursor || []])}
            >
              Próxima
            </Button>
          </Stack>
        </>
      )}
      {campo && (
        <Dialog open fullWidth maxWidth="md" onClose={() => exibir(undefined)}>
          <DialogTitle>
            {campo.Campo} · Parte {campo.Inicio + 1}
          </DialogTitle>
          <DialogContent>
            <Box
              component="pre"
              sx={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}
            >
              {Array.from(campo.texto).slice(0, 16384).join("")}
            </Box>
          </DialogContent>
          <DialogActions>
            {[-1, 1].map((n) => (
              <Button
                key={n}
                disabled={
                  ocupado ||
                  (n === -1
                    ? !campo.Inicio
                    : Array.from(campo.texto).length <= 16384)
                }
                onClick={() =>
                  trecho(campo.Campo, campo.Linha, campo.Inicio + n)
                }
              >
                {n === -1 ? "Anterior" : "Mais conteúdo"}
              </Button>
            ))}
            <Button onClick={() => exibir(undefined)}>Fechar</Button>
          </DialogActions>
        </Dialog>
      )}
    </Stack>
  );
}
