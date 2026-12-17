import {
  Table,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
  TableContainer,
} from "@mui/material";
import { useEffect, useState } from "react";
import { Button, Alert } from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router-dom";
import { local, resultado } from "./desktop";
import { cliente, conexoes, operacoes } from "./api";
import { Retorno } from "./comum";
export function Barra() {
  const ambiente = useQuery({
    queryKey: ["ambiente"],
    queryFn: () => local().Ambiente(),
  });
  const perfis = conexoes(),
    ops = operacoes(),
    ir = useNavigate();
  const [erro, falhou] = useState("");
  useEffect(() => {
    function tecla(e: KeyboardEvent) {
      if (document.querySelector('[role="dialog"]') || !e.ctrlKey || e.altKey)
        return;
      const rota: Record<string, string> = {
        "1": "/",
        "2": "/conexoes",
        "3": "/explorar",
        "4": "/migrations",
        "5": "/operacoes",
        ",": "/ajustes",
      };
      if (rota[e.key]) {
        e.preventDefault();
        ir(rota[e.key]);
      }
    }
    function falha(e: PromiseRejectionEvent) {
      falhou(String(e.reason));
    }
    window.addEventListener("keydown", tecla);
    window.addEventListener("unhandledrejection", falha);
    const remover = [
      "OperationStarted",
      "OperationCompleted",
      "OperationCancelled",
      "OperationWarning",
      "OperationFailed",
    ].map((n) => window.runtime.EventsOn(n, () => cliente.invalidateQueries()));
    return () => {
      remover.forEach((fn) => fn());
      window.removeEventListener("keydown", tecla);
      window.removeEventListener("unhandledrejection", falha);
    };
  }, [ir]);
  return (
    <>
      {(erro || ambiente.error) && (
        <Alert
          className="avisoNativo"
          severity="error"
          onClose={() => falhou("")}
        >
          {erro || ambiente.error?.message}
        </Alert>
      )}
      <div className="rodape">
        <span>{ambiente.data ? "Pronto" : "Abrindo…"}</span>
        <Link to="/conexoes">{perfis.data?.length ?? "—"} conexões</Link>
        <Link to="/operacoes">
          {ops.data?.filter((x) => !x.Fim).length ?? "—"} em andamento
        </Link>
        <Link to="/ajustes" title={ambiente.data?.Projeto}>
          {ambiente.data?.Projeto}
        </Link>
        <b>v{ambiente.data?.Versao}</b>
      </div>
    </>
  );
}
export function Preferencias() {
  const ambiente = useQuery({
    queryKey: ["ambiente"],
    queryFn: () => local().Ambiente(),
  });
  const [msg, mostrar] = useState("");
  return (
    <section>
      <h2>Projeto de migrations</h2>
      <code>{ambiente.data?.Projeto}</code>
      <p>
        Selecione apenas pastas de confiança. As configurações podem indicar
        scripts e executáveis.
      </p>
      <div className="acoes">
        <Button
          onClick={async () => {
            if (await local().SelecionarProjeto()) {
              cliente.clear();
              location.reload();
            }
          }}
        >
          Selecionar pasta
        </Button>
        <Button onClick={() => local().AbrirPasta("projeto")}>
          Abrir projeto
        </Button>
        <Button onClick={() => local().AbrirPasta("logs")}>Abrir logs</Button>
      </div>
      <h2>Ferramentas PostgreSQL</h2>
      <p>
        Para atualização lógica, selecione a pasta bin da versão de destino com
        pg_dump e pg_restore. Se existir, upgrade.yaml do projeto tem
        prioridade.
      </p>
      <code>
        {ambiente.data?.Ferramentas || "Diretório ainda não selecionado"}
      </code>
      <div className="acoes">
        <Button
          onClick={async () => {
            if (await local().SelecionarFerramentas()) await ambiente.refetch();
          }}
        >
          Selecionar ferramentas
        </Button>
      </div>
      <h2>Cópia da base local</h2>
      <p>
        Inclui conexões, histórico do aplicativo e auditoria. A restauração
        exige a mesma chave do sistema. Preserve SQL, YAML e backups externos
        separadamente.
      </p>
      <div className="acoes">
        <Button
          variant="outlined"
          onClick={async () =>
            mostrar("Backup criado em " + (await local().Backup()))
          }
        >
          Criar backup
        </Button>
        <Button onClick={() => local().AbrirPasta("backups")}>
          Abrir backups
        </Button>
        <Button
          onClick={async () => {
            if (await local().Restaurar())
              mostrar(
                "Restauração agendada. Feche e reabra o aplicativo antes de continuar.",
              );
          }}
        >
          Restaurar arquivo
        </Button>
      </div>
      {msg && <Alert severity="info">{msg}</Alert>}
      <p>
        Ctrl + 1 a 5 abre Visão geral, Conexões, Explorador, Migrations e
        Operações. Ctrl + vírgula abre Configurações.
      </p>
    </section>
  );
}
type Pagina = { Colunas: string[]; Linhas: (string | null)[][]; Mais: boolean };
export function DadosTabela({
  id,
  esquema,
  tabela,
}: {
  id: string;
  esquema: string;
  tabela: string;
}) {
  const [pagina, virar] = useState(0);
  const q = useQuery({
    queryKey: ["pagina", id, esquema, tabela, pagina],
    queryFn: () =>
      resultado<Pagina>(local().Dados(id, esquema, tabela, pagina)),
    gcTime: 0,
  });
  return (
    <>
      <Retorno q={q} />
      <p>
        Somente leitura · até 50 linhas por página. Valores longos são
        abreviados. Alterações simultâneas podem mudar a ordem.
      </p>
      {q.data && !q.data.Linhas.length && (
        <Alert severity="info">Nenhuma linha nesta página.</Alert>
      )}
      <div className="rolagem">
        <TableContainer>
          <Table aria-label="Dados da tabela">
            <TableHead>
              <TableRow>
                {q.data?.Colunas.map((c) => (
                  <TableCell key={c}>{c}</TableCell>
                ))}
              </TableRow>
            </TableHead>
            <TableBody>
              {q.data?.Linhas.map((l, i) => (
                <TableRow hover key={i}>
                  {l.map((v, j) => (
                    <TableCell key={j}>{v ?? <em>NULL</em>}</TableCell>
                  ))}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      </div>
      <div className="linha">
        <Button
          disabled={q.isFetching || !pagina}
          onClick={() => virar(pagina - 1)}
        >
          Anterior
        </Button>
        Página {pagina + 1}
        <Button
          disabled={q.isFetching || !q.data?.Mais}
          onClick={() => virar(pagina + 1)}
        >
          Próxima
        </Button>
      </div>
    </>
  );
}
