import {
  Tabs,
  Tab,
  TextField,
  TableContainer,
  Table,
  TableBody,
  TableRow,
  TableCell,
} from "@mui/material";
import { SimpleTreeView, TreeItem } from "@mui/x-tree-view";
import { desktop } from "./desktop";
import { DadosTabela } from "./nativo";
import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import { Button } from "@mui/material";
import { ReactFlow, Controls, Background } from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import hljs from "highlight.js/lib/core";
import sql from "highlight.js/lib/languages/sql";
import { consulta } from "./api";
import { Titulo, Retorno, Perfil } from "./comum";
hljs.registerLanguage("sql", sql);
export function Codigo({ texto }: { texto: string }) {
  return (
    <pre
      dangerouslySetInnerHTML={{
        __html: hljs.highlight(texto, { language: "sql" }).value,
      }}
    />
  );
}
export type Objeto = {
  Esquema: string;
  Nome: string;
  Tipo: string;
  Colunas: string[];
  Restricoes: string[];
  Indices: string[];
  Referencias: string[];
  Dependencias: string[];
  Definicao: string;
  Comentario: string;
  Linhas: number;
  Bytes: number;
};
const aspas = (s: string) => '"' + s.replaceAll('"', '""') + '"';
export function ddl(o: Objeto) {
  return (
    o.Definicao ||
    (o.Tipo === "Tabela"
      ? "CREATE TABLE " +
        aspas(o.Esquema) +
        "." +
        aspas(o.Nome) +
        " (\n  " +
        [...o.Colunas, ...o.Restricoes].join(",\n  ") +
        "\n);"
      : (o.Colunas || []).join("\n"))
  );
}
function Diagrama({ lista }: { lista: Objeto[] }) {
  const tabelas = lista.filter((x) => x.Tipo === "Tabela").slice(0, 24);
  const ids = tabelas.map((t) => JSON.stringify([t.Esquema, t.Nome]));
  return (
    <>
      <p>Até 24 tabelas por vez. Filtre a árvore para ajustar o recorte.</p>
      <div style={{ height: 500 }}>
        <ReactFlow
          key={ids.join()}
          fitView
          defaultNodes={tabelas.map((o, i) => ({
            id: ids[i],
            position: { x: (i % 3) * 295, y: Math.floor(i / 3) * 280 },
            style: { width: 250 },
            data: {
              label: (
                <>
                  <b>{o.Nome}</b>
                  {o.Restricoes.filter((r) => /PRIMARY|FOREIGN/.test(r)).map(
                    (x) => (
                      <div key={x}>{x}</div>
                    ),
                  )}
                </>
              ),
            },
          }))}
          defaultEdges={tabelas.flatMap((o, i) =>
            o.Referencias.map((n) => JSON.stringify([o.Esquema, n]))
              .filter((n) => ids.includes(n))
              .map((target) => ({ id: i + target, source: ids[i], target })),
          )}
        >
          <Controls />
          <Background />
        </ReactFlow>
      </div>
    </>
  );
}
export default function Explorar() {
  const [url] = useSearchParams(),
    [id, mudar] = useState(url.get("id") || ""),
    [filtro, filtrar] = useState(""),
    [obj, selecionar] = useState<Objeto>(),
    [aba, ver] = useState("Colunas");
  const q = consulta<Objeto[]>("databases/" + id, !!id),
    lista = (q.data || []).filter((x) =>
      (x.Esquema + "." + x.Nome).toLowerCase().includes(filtro.toLowerCase()),
    );
  const abas = obj
    ? {
        Colunas: obj.Colunas,
        Relações: obj.Referencias,
        Índices: obj.Indices,
        Restrições: obj.Restricoes,
        Dependências: obj.Dependencias,
        DDL: [ddl(obj)],
      }
    : {};
  return (
    <>
      <Titulo
        nome="Explorador"
        descricao="Catálogo PostgreSQL somente para leitura."
      />
      <div className="acoes">
        <Perfil
          valor={id}
          mudar={(v) => {
            mudar(v);
            selecionar(undefined);
          }}
        />
        <TextField
          label="Filtrar objetos"
          value={filtro}
          onChange={(e) => filtrar(e.target.value)}
        />

        <Button onClick={() => ver("Diagrama")}>Diagrama</Button>
      </div>
      <Retorno q={q} />
      <div className="arvore">
        <section>
          <h2>Schemas</h2>
          {!lista.length && (
            <p>{id ? "Nenhum objeto encontrado." : "Selecione uma conexão."}</p>
          )}
          <SimpleTreeView
            key={id + !!filtro + q.isSuccess}
            aria-label="Objetos por schema"
            defaultExpandedItems={[
              ...new Set(
                lista.flatMap((x) => [
                  JSON.stringify([x.Esquema]),
                  JSON.stringify([x.Esquema, "Tabela"]),
                ]),
              ),
            ]}
          >
            {[...new Set(lista.map((x) => x.Esquema))].map((n) => (
              <TreeItem itemId={JSON.stringify([n])} key={n} label={n}>
                {[
                  ...new Set(
                    lista.filter((x) => x.Esquema === n).map((x) => x.Tipo),
                  ),
                ].map((tipo) => (
                  <TreeItem
                    itemId={JSON.stringify([n, tipo])}
                    key={tipo}
                    label={tipo}
                  >
                    {lista
                      .filter((x) => x.Esquema === n && x.Tipo === tipo)
                      .slice(0, 100)
                      .map((o, i) => {
                        const chave = JSON.stringify([n, tipo, o.Nome, i]);
                        return (
                          <TreeItem
                            key={chave}
                            itemId={chave}
                            label={o.Nome}
                            onClick={() => {
                              selecionar(o);
                              ver(o.Colunas?.length ? "Colunas" : "DDL");
                            }}
                          />
                        );
                      })}
                  </TreeItem>
                ))}
              </TreeItem>
            ))}
          </SimpleTreeView>
          <p>
            Até 100 por categoria. Use o filtro para localizar outros objetos.
          </p>
        </section>
        <section>
          {aba === "Diagrama" ? (
            <Diagrama lista={lista} />
          ) : obj ? (
            <>
              <h2>
                {obj.Esquema}.{obj.Nome}
              </h2>
              <p>{obj.Comentario}</p>
              <Tabs
                value={aba}
                onChange={(_, v) => ver(v)}
                aria-label="Detalhes do objeto"
              >
                {[
                  ...(desktop && obj.Tipo === "Tabela" ? ["Dados"] : []),
                  ...Object.keys(abas),
                ].map((k) => (
                  <Tab value={k} label={k} key={k} />
                ))}
              </Tabs>
              {aba === "Dados" ? (
                <DadosTabela
                  key={JSON.stringify([id, obj.Esquema, obj.Nome])}
                  id={id}
                  esquema={obj.Esquema}
                  tabela={obj.Nome}
                />
              ) : aba === "DDL" ? (
                <>
                  <p>Definição de referência, parcial para tabelas.</p>
                  <Codigo texto={ddl(obj)} />
                </>
              ) : (
                <TableContainer>
                  <Table aria-label={aba}>
                    <TableBody>
                      {(abas[aba as keyof typeof abas] || []).map((x, i) => (
                        <TableRow hover key={i}>
                          <TableCell>
                            <code>{x}</code>
                          </TableCell>
                        </TableRow>
                      ))}
                      {!abas[aba as keyof typeof abas]?.length && (
                        <TableRow>
                          <TableCell>Nenhum item.</TableCell>
                        </TableRow>
                      )}
                    </TableBody>
                  </Table>
                </TableContainer>
              )}
            </>
          ) : (
            <p>Escolha uma conexão e selecione um objeto.</p>
          )}
        </section>
      </div>
    </>
  );
}
