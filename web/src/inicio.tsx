import {
  Table,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
  TableContainer,
} from "@mui/material";
import { Button } from "@mui/material";
import { Database, ArrowUpRight, Plus } from "lucide-react";
import { Link } from "react-router-dom";
import { BarChart } from "@mui/x-charts/BarChart";
import { consulta, conexoes, operacoes, nomes, data, duracao } from "./api";
import { Titulo, Retorno, Estado } from "./comum";
export default function Inicio({ admin }: { admin: boolean }) {
  const q = conexoes(),
    o = operacoes(),
    c = q.data || [],
    ops = o.data || [];
  const resumo = consulta<{
    Bancos: number;
    Atualizacoes: number;
    Intervencoes: number;
    FalhasValidacao: number;
    Validacoes: {
      Nome: string;
      Data: string;
      Aplicadas: number;
      Pendentes: number;
      Incompletas: number;
      Divergentes: number;
    }[];
  }>("dashboard/summary", true, 15000);
  const tipos = [...new Set(ops.map((x) => x.Tipo))];
  return (
    <>
      <Titulo
        nome="Visão geral"
        descricao="Disponibilidade das conexões e atividade da instalação local."
      >
        {admin && (
          <Button
            component={Link}
            to="/conexoes"
            variant="contained"
            startIcon={<Plus size={16} />}
          >
            Gerenciar conexões
          </Button>
        )}
      </Titulo>
      <Retorno q={q} />
      <Retorno q={o} />
      {q.data && o.data && (
        <section className="metricas">
          {[
            [
              "Conexões",
              c.length,
              c.filter((x) => x.Estado === "Disponível").length +
                " disponíveis",
            ],
            [
              "Falhas de conexão",
              c.filter((x) => x.Estado === "Falha").length,
              "No último teste",
            ],
            [
              "Em execução",
              ops.filter((x) => !x.Fim).length,
              "Operações ativas",
            ],
            [
              "Exigem revisão",
              ops.filter((x) =>
                ["RecoveryRequired", "Failed"].includes(x.Estado),
              ).length,
              "Falhas e interrupções",
            ],
          ].map(([nome, n, detalhe]) => (
            <div key={nome}>
              <strong>{nome}</strong>
              <b>{n}</b>
              {detalhe}
            </div>
          ))}
        </section>
      )}
      <section>
        <div className="titulo">
          <h2>Atividade recente</h2>
          <Link to="/operacoes">Ver operações ↗</Link>
        </div>
        {ops.length ? (
          <TableContainer>
            <Table aria-label="Atividade recente">
              <TableHead>
                <TableRow>
                  {["Operação", "Banco", "Início", "Duração", "Estado"].map(
                    (x) => (
                      <TableCell key={x}>{x}</TableCell>
                    ),
                  )}
                </TableRow>
              </TableHead>
              <TableBody>
                {ops.slice(0, 7).map((x) => (
                  <TableRow hover key={x.ID}>
                    <TableCell>
                      <Link to={"/operacoes/" + x.ID}>
                        {nomes[x.Tipo] || x.Tipo}
                      </Link>
                    </TableCell>
                    <TableCell>
                      {x.Origem} {x.Destino && "→ " + x.Destino}
                    </TableCell>
                    <TableCell>{data(x.Inicio)}</TableCell>
                    <TableCell>{duracao(x)}</TableCell>
                    <TableCell>
                      <Estado valor={x.Estado} />
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </TableContainer>
        ) : (
          o.data && (
            <div className="vazio">
              <Database size={31} />
              <h2>
                {c.length
                  ? "Nenhuma operação registrada"
                  : "Conecte seu primeiro banco"}
              </h2>
              <p>
                {c.length
                  ? "As execuções do MigrateX aparecerão aqui."
                  : "Cadastre uma conexão PostgreSQL para explorar tabelas e planejar mudanças."}
              </p>
              <Button
                component={Link}
                to={c.length ? "/explorar" : "/conexoes"}
                endIcon={<ArrowUpRight size={16} />}
              >
                {c.length ? "Explorar banco" : "Abrir conexões"}
              </Button>
            </div>
          )
        )}
      </section>
      {c.length > 0 && (
        <section>
          <h2>Conexões</h2>
          {c.slice(0, 6).map((x) => (
            <div key={x.ID} className="linha">
              <Link to={"/explorar?id=" + x.ID}>{x.Nome}</Link>
              <span>
                {x.Banco} · {x.Ambiente}
              </span>
              <Estado valor={x.Estado} />
            </div>
          ))}
        </section>
      )}
      {resumo.error && <Retorno q={resumo} />}
      {resumo.data && c.length > 0 && (
        <section>
          <h2>Estado dos bancos</h2>
          <div className="linha">
            <span>{resumo.data.Bancos} bancos disponíveis</span>
            <span>{resumo.data.Atualizacoes} atualizações concluídas</span>
            <span>{resumo.data.Intervencoes} intervenções necessárias</span>
            <span>{resumo.data.FalhasValidacao} validações com falha</span>
          </div>
          <h3>Última validação de migrations por conexão</h3>
          {resumo.data.Validacoes?.map((v) => (
            <div key={v.Nome} className="linha">
              <b>{v.Nome}</b>
              {data(v.Data)} · {v.Aplicadas} aplicadas · {v.Pendentes} pendentes
              · {v.Incompletas} incompletas · {v.Divergentes} divergentes
            </div>
          )) ?? (
            <p>
              Execute a validação de histórico em Migrations para consultar os
              totais.
            </p>
          )}
        </section>
      )}
      {ops.length > 2 && (
        <section>
          <h2>Operações por tipo</h2>
          <BarChart
            height={240}
            xAxis={[
              { data: tipos.map((x) => nomes[x] || x), scaleType: "band" },
            ]}
            series={[
              {
                data: tipos.map((x) => ops.filter((y) => y.Tipo === x).length),
                color: "#098579",
              },
            ]}
          />
        </section>
      )}
    </>
  );
}
