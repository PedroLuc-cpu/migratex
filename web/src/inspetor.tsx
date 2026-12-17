import { useState, useRef } from "react";
import {
  Alert,
  Box,
  Button,
  Chip,
  LinearProgress,
  ListItemButton,
  MenuItem,
  Paper,
  Stack,
  Tab,
  Tabs,
  TextField,
  Typography,
} from "@mui/material";
import { DataGrid, type GridColDef } from "@mui/x-data-grid";
import { ptBR } from "@mui/x-data-grid/locales";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { local, resultado } from "./desktop";
import { Confirmar, Expansivel } from "./comum";
import { Codigo } from "./explorar";
import { Dados } from "./registros";
type Grupo = { esquema: string; tipo: string; total: number };
type Resumo = {
  Grupos: Grupo[];
  Banco: string;
  PostgreSQL: string;
  Tamanho: string;
  Encoding: string;
  Locale: string;
  Collation: string;
  "Registros estimados": number | null;
};
type Item = {
  Classe: string;
  ID: string;
  Esquema: string;
  Nome: string;
  Tipo: string;
};
type Registro = Record<string, string | boolean | number | null>;
export type Coluna = Registro & {
  Nome: string;
  Tipo: string;
  Legivel: boolean;
  PK: number;
};
type Detalhe = Item & {
  DDL: string;
  Colunas: Coluna[];
  Indices: Registro[];
  Restricoes: Registro[];
  Dependencias: Registro[];
  Relacoes: Registro[];
};
export type Ler = <T>(acao: string, parametros?: object) => Promise<T>;
const estados: Record<string, string> = {
  Stopped: "Parado",
  Unavailable: "Indisponível",
  Available: "Disponível",
  Removed: "Removido",
};
const abas = [
  "Dados",
  "Colunas",
  "Restrições",
  "Índices",
  "Relacionamentos",
  "DDL",
  "Dependências",
];
const faixa = { alignItems: "center", flexWrap: "wrap", gap: 1 };
function Metadados({
  linhas,
  abrir,
}: {
  linhas?: Registro[];
  abrir: (id: string) => void;
}) {
  const [texto, ver] = useState("");
  if (!linhas?.length)
    return <Alert severity="info">Nenhum item registrado no catálogo.</Alert>;
  const campos: GridColDef[] = Object.keys(linhas[0]).map((field) => ({
    field,
    width: field === "Definição" || field === "Objeto" ? 420 : 150,
    renderCell: ({ value }) =>
      field === "Abrir" && value ? (
        <Button onClick={() => abrir(value)}>Ver objeto</Button>
      ) : value === true ? (
        "Sim"
      ) : value === false ? (
        "Não"
      ) : (
        String(value ?? "—")
      ),
  }));
  return (
    <>
      {linhas.length > 2000 && (
        <Alert severity="warning">Exibindo os primeiros 2.000 vínculos.</Alert>
      )}
      <Box sx={{ height: 380 }}>
        <DataGrid
          aria-label="Metadados do catálogo"
          columns={campos}
          rows={linhas.slice(0, 2000).map((r, id) => ({ ...r, id }))}
          localeText={ptBR.components.MuiDataGrid.defaultProps.localeText}
          density="compact"
          onCellClick={({ row }) =>
            ver(row.Definição || row.Objeto || row.Comentario || "")
          }
        />
      </Box>
      {texto && <Codigo texto={texto} />}
    </>
  );
}
function Objeto({
  d,
  ler,
  abrir,
  ocupado,
}: {
  d: Detalhe;
  ler: Ler;
  abrir: (id: string) => void;
  ocupado: boolean;
}) {
  const [aba, mudar] = useState(
    d.Tipo === "Tabela" ? 0 : d.Colunas?.length ? 1 : 5,
  );
  const [copia, marcar] = useState("");
  const grupos = [
    null,
    d.Colunas,
    d.Restricoes,
    d.Indices,
    d.Relacoes,
    null,
    d.Dependencias,
  ];
  return (
    <Stack spacing={1}>
      <Typography variant="h3" sx={{ overflowWrap: "anywhere" }}>
        {d.Esquema}.{d.Nome} · {d.Tipo}
      </Typography>
      <Tabs
        variant="scrollable"
        value={aba}
        onChange={(_, v) => mudar(v)}
        aria-label="Inspeção do objeto"
      >
        {abas.map(
          (a, i) =>
            (i === 0 ? d.Tipo === "Tabela" : i === 5 || grupos[i]) && (
              <Tab key={a} label={a} value={i} />
            ),
        )}
      </Tabs>
      {aba === 0 ? (
        <Dados colunas={d.Colunas} ler={ler} objeto={d.ID} ocupado={ocupado} />
      ) : aba === 5 ? (
        <>
          <Typography variant="caption">
            PostgreSQL · Referência do catálogo, somente leitura
          </Typography>
          {d.DDL ? (
            <>
              <Button
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText(d.DDL);
                    marcar("Copiado");
                  } catch {
                    marcar("Selecione o SQL para copiar manualmente");
                  }
                }}
              >
                {copia || "Copiar definição"}
              </Button>
              <Codigo texto={d.DDL} />
            </>
          ) : (
            <Alert severity="info">Definição indisponível.</Alert>
          )}
        </>
      ) : (
        <>
          {aba === 6 && (
            <Typography>
              Vínculos formais do catálogo. Referências dinâmicas podem estar
              ausentes.
            </Typography>
          )}
          <Metadados key={aba} linhas={grupos[aba] ?? []} abrir={abrir} />
        </>
      )}
    </Stack>
  );
}
async function chamar<T>(id: string, Acao: string, params: object = {}) {
  return resultado<T>(local().Inspecionar(id, { Acao, ...params }));
}
export function Inspetor({
  id,
  catalogo,
}: {
  id: string;
  catalogo: (
    abrir?: (o: Pick<Item, "Nome" | "Tipo" | "Esquema">) => void,
  ) => import("react").ReactNode;
}) {
  const painel = useRef<HTMLDivElement>(null);
  async function localizar(o: Pick<Item, "Nome" | "Tipo" | "Esquema">) {
    painel.current?.scrollIntoView({ block: "start" });
    const Tipo =
      (
        {
          "View materializada": "Materializada",
          Sequência: "Sequence",
        } as Record<string, string>
      )[o.Tipo] || o.Tipo;
    buscar(o.Nome);
    filtrar(tipos.includes(Tipo) ? Tipo : "");
    await consultar({
      Esquema: o.Esquema,
      Tipo: tipos.includes(Tipo) ? Tipo : "",
      Busca: o.Nome,
      Inicio: 0,
    });
  }
  const cache = useQueryClient();
  const [estado, definir] = useState(""),
    [resumo, resumir] = useState<Resumo>(),
    [lista, listar] = useState<Item[]>(),
    [objeto, selecionar] = useState<Detalhe>(),
    [erro, falhou] = useState(""),
    [acao, executar] = useState(""),
    [busca, buscar] = useState(""),
    [tipo, filtrar] = useState(""),
    [pagina, paginar] = useState({
      Inicio: 0,
      Tipo: "",
      Esquema: "",
      Busca: "",
    });
  const trava = useRef(false);
  const inicial = useQuery({
    queryKey: ["ambiente", id],
    queryFn: async () => {
      const situacao = await chamar<string>(id, "estado");
      return {
        situacao,
        resumo:
          situacao === "Available"
            ? await chamar<Resumo>(id, "resumo")
            : undefined,
      };
    },
    retry: (n, e) => n < 2 && String(e).includes("Aguarde"),
    refetchOnWindowFocus: false,
    gcTime: 0,
  });
  const atual = estado || inicial.data?.situacao || "",
    info = resumo || inicial.data?.resumo;
  const ocupado = !!acao || inicial.isFetching;
  const ler: Ler = async <T,>(a: string, params?: object) => {
    if (trava.current) throw Error("Aguarde a leitura atual.");
    trava.current = true;
    executar(a);
    falhou("");
    try {
      return await chamar<T>(id, a, params);
    } catch (e) {
      falhou(String(e));
      if (String(e).includes("Ambiente indisponível")) definir("Unavailable");
      throw e;
    } finally {
      trava.current = false;
      executar("");
    }
  };
  async function controlar(a: string) {
    try {
      const v = await ler<string>(a, {
        Confirmacao: a === "remover" ? id : "",
      });
      definir(v);
      if (v === "Available") {
        resumir(await ler<Resumo>("resumo"));
      } else {
        selecionar(undefined);
        listar(undefined);
      }
    } catch (e) {
      if (a === "remover") throw e;
    }
  }
  async function atualizar() {
    await ler("inventario");
    await cache.invalidateQueries({
      queryKey: ["operations/" + id],
    });
    resumir(await ler<Resumo>("resumo"));
    if (lista) await consultar(pagina);
    if (objeto) await abrir(objeto.ID, objeto.Classe);
  }
  async function abrir(Objeto: string, Classe = "pg_class") {
    try {
      selecionar(await ler<Detalhe>("detalhes", { Objeto, Classe }));
    } catch {
      selecionar(undefined);
    }
  }
  async function consultar(p: typeof pagina) {
    try {
      const v = await ler<Item[]>("objetos", p);
      listar(v);
      paginar(p);
    } catch {
      listar(undefined);
    }
  }
  const grupos = info?.Grupos || [],
    tipos = Array.from(new Set(grupos.map((g) => g.tipo)));
  return (
    <>
      <Paper ref={painel} variant="outlined" sx={{ p: 2, my: 2 }}>
        <Stack spacing={1.5}>
          <Stack direction="row" sx={faixa}>
            <Typography variant="h2">Database Inspector</Typography>
            {atual && (
              <Chip
                color={atual === "Available" ? "success" : "default"}
                label={estados[atual] || atual}
              />
            )}
            {atual !== "Removed" && (
              <>
                <Button disabled={ocupado} onClick={() => controlar("estado")}>
                  Reconectar
                </Button>
                {atual === "Available" ? (
                  <>
                    <Button
                      disabled={ocupado}
                      onClick={() => atualizar().catch(() => undefined)}
                    >
                      Atualizar inventário
                    </Button>
                    <Button
                      disabled={ocupado}
                      onClick={() => controlar("parar")}
                    >
                      Parar
                    </Button>
                  </>
                ) : (
                  atual && (
                    <Button
                      disabled={ocupado}
                      onClick={() => controlar("iniciar")}
                    >
                      Iniciar
                    </Button>
                  )
                )}
                {atual && (
                  <Confirmar
                    titulo="Remover ambiente"
                    frase={id}
                    desativado={ocupado}
                    acao={() => controlar("remover")}
                  >
                    <Alert severity="warning">
                      O contêiner e seu volume de análise serão excluídos. O
                      backup original e o inventário salvo permanecem.
                    </Alert>
                  </Confirmar>
                )}
              </>
            )}
          </Stack>
          {ocupado && <LinearProgress aria-label="Consultando ambiente" />}
          {[
            "dados",
            "campo",
            "inventario",
            "detalhes",
            "objetos",
            "resumo",
          ].includes(acao) && (
            <Button onClick={() => local().Cancelar("inspetor:" + id)}>
              Cancelar leitura
            </Button>
          )}
          {(erro || (!estado && inicial.error)) && (
            <Alert severity="error">{erro || String(inicial.error)}</Alert>
          )}
          {atual && atual !== "Available" && (
            <Alert severity="warning">
              Sem leitura ao vivo.{" "}
              {atual === "Stopped"
                ? "Inicie o ambiente para consultar os registros."
                : "Confira o Docker ou crie outra restauração pelo backup original."}
            </Alert>
          )}
          {atual === "Available" && info && (
            <>
              <Typography variant="body2">
                {info.Banco} · PostgreSQL {info.PostgreSQL} · {info.Encoding} ·
                Collation {info.Collation} · Locale {info.Locale} ·{" "}
                {info.Tamanho} · Registros estimados:{" "}
                {info["Registros estimados"]?.toLocaleString("pt-BR") ??
                  "indisponível"}
              </Typography>
              <Box
                sx={{
                  display: "grid",
                  gridTemplateColumns: { xs: "1fr", md: "245px minmax(0,1fr)" },
                  gap: 2,
                }}
              >
                <Stack
                  spacing={1}
                  sx={{ maxHeight: 570, overflow: "auto", pr: 1 }}
                >
                  <Button onClick={() => selecionar(undefined)}>
                    Visão geral
                  </Button>
                  <Box
                    component="form"
                    onSubmit={(e) => {
                      e.preventDefault();
                      consultar({
                        Inicio: 0,
                        Esquema: "",
                        Tipo: tipo,
                        Busca: busca,
                      });
                    }}
                  >
                    <TextField
                      fullWidth
                      label="Nome do objeto"
                      value={busca}
                      onChange={(e) => buscar(e.target.value)}
                    />
                    <TextField
                      fullWidth
                      sx={{ mt: 1 }}
                      select
                      label="Tipo"
                      value={tipo}
                      onChange={(e) => filtrar(e.target.value)}
                    >
                      <MenuItem value="">Todos</MenuItem>
                      {tipos.map((t) => (
                        <MenuItem key={t} value={t}>
                          {t}
                        </MenuItem>
                      ))}
                    </TextField>
                    <Button type="submit" disabled={ocupado}>
                      Pesquisar
                    </Button>
                  </Box>
                  {lista && (
                    <Box>
                      <Button onClick={() => listar(undefined)}>
                        Voltar aos schemas
                      </Button>
                      {!lista.length && (
                        <Typography>Nenhum objeto encontrado.</Typography>
                      )}
                      {lista.slice(0, 100).map((o) => (
                        <ListItemButton
                          key={o.Classe + o.ID}
                          selected={
                            objeto?.ID === o.ID && objeto.Classe === o.Classe
                          }
                          disabled={ocupado}
                          sx={{ display: "block", overflowWrap: "anywhere" }}
                          onClick={() => abrir(o.ID, o.Classe)}
                        >
                          <Typography variant="caption">
                            {o.Esquema} · {o.Tipo}
                          </Typography>
                          <Typography>{o.Nome}</Typography>
                        </ListItemButton>
                      ))}
                      {[-100, 100].map((n) => (
                        <Button
                          key={n}
                          disabled={
                            ocupado ||
                            (n < 0 ? !pagina.Inicio : lista.length <= 100)
                          }
                          onClick={() =>
                            consultar({ ...pagina, Inicio: pagina.Inicio + n })
                          }
                        >
                          {n < 0 ? "Anterior" : "Mais objetos"}
                        </Button>
                      ))}
                    </Box>
                  )}
                  <Box hidden={!!lista}>
                    {grupos
                      .filter((g) => g.tipo === "Schema")
                      .map((s) => (
                        <Expansivel key={s.esquema} titulo={s.esquema}>
                          {grupos
                            .filter((g) => g.esquema === s.esquema)
                            .map((g) => (
                              <ListItemButton
                                key={g.tipo}
                                disabled={ocupado}
                                onClick={() =>
                                  consultar({
                                    Inicio: 0,
                                    Esquema: g.esquema,
                                    Tipo: g.tipo,
                                    Busca: "",
                                  })
                                }
                              >
                                {g.tipo} · {g.total}
                              </ListItemButton>
                            ))}
                        </Expansivel>
                      ))}
                  </Box>
                </Stack>
                <Box sx={{ minWidth: 0 }}>
                  {objeto ? (
                    <Objeto
                      key={objeto.Classe + objeto.ID}
                      d={objeto}
                      ler={ler}
                      ocupado={ocupado}
                      abrir={abrir}
                    />
                  ) : (
                    <>
                      <Typography variant="h3">
                        Objetos por categoria · contagem exata
                      </Typography>
                      {[
                        "Schema",
                        "Tabela",
                        "Particionada",
                        "View",
                        "Materializada",
                        "Sequence",
                        "Função",
                        "Procedure",
                        "Trigger",
                        "Índice",
                        "Restrição",
                        "Tipo",
                      ].map((t) => (
                        <ListItemButton
                          key={t}
                          disabled={ocupado || !tipos.includes(t)}
                          onClick={() =>
                            consultar({
                              Inicio: 0,
                              Esquema: "",
                              Tipo: t,
                              Busca: "",
                            })
                          }
                        >
                          {t} ·{" "}
                          {grupos
                            .filter((g) => g.tipo === t)
                            .reduce((a, g) => a + g.total, 0)}
                        </ListItemButton>
                      ))}
                    </>
                  )}
                </Box>
              </Box>
            </>
          )}
        </Stack>
      </Paper>
      {catalogo(atual === "Available" && !ocupado ? localizar : undefined)}
    </>
  );
}
