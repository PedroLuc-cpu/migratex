import { desktop } from "./desktop";
import { useState } from "react";
import { Button, Alert } from "@mui/material";
import { Link, useNavigate } from "react-router-dom";
import { Titulo, Estado, Confirmar, Perfil, Retorno } from "./comum";
import { conexoes, consulta, iniciar, data } from "./api";
import { acompanhar } from "./operacoes";
type Banco = { Alias: string; Versao: string };
type Plano = {
  ID: string;
  Origem: Banco;
  Destino: Banco;
  Estrategia: string;
  Backup: string;
  Riscos: string[];
  Recuperacao: string;
  Indisponibilidade: string;
  Etapas: string[];
  Verificacoes: { Item: string; Resultado: string; Detalhe: string }[];
};
type Historico = {
  ID: string;
  Plano: Plano;
  Estado: string;
  Inicio: string;
  DuracaoMS: number;
  Backup: unknown;
  Validacao: unknown;
};
export default function Upgrade({ admin }: { admin: boolean }) {
  const [a, origem] = useState(""),
    [b, destino] = useState(""),
    [modo, estrategia] = useState("logical"),
    [id, abrir] = useState(""),
    [erro, falhar] = useState(""),
    [suspensas, confirmar] = useState(false),
    [parada, parar] = useState(false),
    [filtro, filtrar] = useState("");
  const c = conexoes().data || [],
    q = acompanhar<Plano>(id),
    h = consulta<Historico[]>("upgrades", true, 15000),
    ir = useNavigate();
  const op = q.op,
    p = op?.Resultado,
    d = c.find((x) => x.ID === b),
    pedido = { Origem: a, Destino: b, Estrategia: modo };
  function limpar() {
    abrir("");
    falhar("");
    confirmar(false);
    parar(false);
  }
  async function executar(tipo: string) {
    try {
      const novo = await iniciar({ ...pedido, Tipo: tipo, Plano: p?.ID || "" });
      if (tipo === "inspecionar") ir("/operacoes/" + novo);
      else abrir(novo);
    } catch (e) {
      falhar(String(e));
    }
  }
  return (
    <>
      <Titulo
        nome="Atualizações"
        descricao="Planeje a atualização entre dois clusters PostgreSQL existentes."
      >
        <Link to="/conexoes">Cadastrar destino ↗</Link>
      </Titulo>
      <section>
        <h2>1. Origem e destino</h2>
        {desktop && (
          <p>
            Antes de planejar,{" "}
            <Link to="/ajustes">selecione as ferramentas do PostgreSQL</Link>. O
            modo físico exige Linux e configuração local.
          </p>
        )}
        <div className="dupla">
          {[a, b].map((v, i) => {
            const perfil = c.find((x) => x.ID === v);
            return (
              <div key={i}>
                <Perfil
                  rotulo={i ? "Destino" : "Origem"}
                  valor={v}
                  mudar={(valor) => {
                    limpar();
                    (i ? destino : origem)(valor);
                  }}
                />
                {perfil && (
                  <p>
                    {perfil.Host} · {perfil.Ambiente} ·{" "}
                    {perfil.Versao || "Sem versão confirmada"} · {perfil.Estado}
                  </p>
                )}
              </div>
            );
          })}
        </div>
        <div className="acoes">
          <label>
            2. Estratégia
            <select
              value={modo}
              onChange={(e) => {
                limpar();
                estrategia(e.target.value);
              }}
            >
              <option value="logical">Lógica · dump e restore</option>
              <option value="physical">Física · pg_upgrade</option>
              <option disabled>Replicação lógica · planejada</option>
            </select>
          </label>
          <Button
            disabled={!a || !admin}
            onClick={() => executar("inspecionar")}
          >
            Inspecionar
          </Button>
          <Button
            disabled={!a || !b || a === b || !admin || (!!id && !op?.Fim)}
            variant="contained"
            onClick={() => executar("planejar")}
          >
            Analisar e planejar
          </Button>
        </div>
        <p>
          {modo === "logical"
            ? "Copia um banco, inclusive entre servidores. Exige destino vazio e suspensão de escritas."
            : "Exige acesso local no Linux, cópia física e parada dos dois clusters."}
        </p>
        {(erro || op?.Erro) && (
          <Alert severity="error">{erro || op?.Erro}</Alert>
        )}
        {id && (
          <Link to={"/operacoes/" + id}>Acompanhar · {q.atual?.Estado}</Link>
        )}
      </section>
      {p?.ID && (
        <section>
          <h2>
            3. Compatibilidade · {p.Origem.Versao} → {p.Destino.Versao}
          </h2>
          {p.Verificacoes.map((x) => (
            <div className="linha" key={x.Item}>
              <b>{x.Item}</b>
              <span>{x.Detalhe}</span>
              <Estado valor={x.Resultado} />
            </div>
          ))}
          <h2>4. Backup e plano</h2>
          <p>{p.Backup}</p>
          <ol>
            {p.Etapas.map((x) => (
              <li key={x}>{x}</li>
            ))}
          </ol>
          <p>{p.Recuperacao}</p>
          <p>{p.Indisponibilidade}</p>
          {p.Riscos.map((x) => (
            <p key={x}>{x}</p>
          ))}
          <p>
            <code>{p.ID}</code>
          </p>
          {p.Verificacoes.every((x) =>
            ["Compatible", "Warning"].includes(x.Resultado),
          ) ? (
            op?.Tipo === "conferir" && op.Estado === "Completed" ? (
              <>
                <label>
                  <input
                    type="checkbox"
                    checked={suspensas}
                    onChange={(e) => confirmar(e.target.checked)}
                  />{" "}
                  Escritas suspensas e backup externo verificado
                </label>
                {modo === "physical" && (
                  <label>
                    <input
                      type="checkbox"
                      checked={parada}
                      onChange={(e) => parar(e.target.checked)}
                    />{" "}
                    Autorizo parar ambos os clusters
                  </label>
                )}
                <Confirmar
                  titulo="Executar atualização"
                  frase={d?.Nome || ""}
                  desativado={!suspensas || (modo === "physical" && !parada)}
                  acao={async () =>
                    ir(
                      "/operacoes/" +
                        (await iniciar({
                          ...pedido,
                          Tipo: "upgrade",
                          Plano: p.ID,
                          Confirmacao: d?.Nome,
                          Suspensas: suspensas,
                          Parada: parada ? p.ID : "",
                        })),
                    )
                  }
                >
                  <p>
                    {p.Origem.Alias} → {p.Destino.Alias} · {p.Estrategia}
                  </p>
                  <p>{p.Indisponibilidade}</p>
                  <p>{p.Backup}</p>
                  <p>{p.Riscos.join(" ")}</p>
                </Confirmar>
              </>
            ) : (
              <Button onClick={() => executar("conferir")}>
                Verificar pré-requisitos
              </Button>
            )
          ) : (
            <Alert severity="error">
              Resolva os impedimentos e gere outro plano.
            </Alert>
          )}
        </section>
      )}
      <section>
        <h2>Histórico de atualizações</h2>
        <Retorno q={h} />
        <label>
          Filtrar histórico
          <input
            value={filtro}
            onChange={(e) => filtrar(e.target.value)}
            placeholder="Versão, estratégia, data ou estado"
          />
        </label>
        {h.data
          ?.filter((x) =>
            [
              x.Inicio,
              x.Plano.Origem.Alias,
              x.Plano.Destino.Alias,
              x.Plano.Estrategia,
              x.Plano.Origem.Versao,
              x.Plano.Destino.Versao,
              x.Estado,
            ]
              .join(" ")
              .toLowerCase()
              .includes(filtro.toLowerCase()),
          )
          .sort((x, y) => y.Inicio.localeCompare(x.Inicio))
          .map((x) => (
            <details key={x.ID}>
              <summary>
                {data(x.Inicio)} · {x.Plano.Origem.Alias} →{" "}
                {x.Plano.Destino.Alias} · <Estado valor={x.Estado} />
              </summary>
              <pre>{JSON.stringify(x, null, 2)}</pre>
              {admin &&
                ["backup", "revalidar"].map((tipo) => (
                  <Button
                    key={tipo}
                    onClick={async () => {
                      try {
                        ir(
                          "/operacoes/" +
                            (await iniciar({
                              Origem: c.find(
                                (y) => y.Nome === x.Plano.Origem.Alias,
                              )?.ID,
                              Destino: c.find(
                                (y) => y.Nome === x.Plano.Destino.Alias,
                              )?.ID,
                              Tipo: tipo,
                              Plano: x.ID,
                            })),
                        );
                      } catch (e) {
                        falhar(String(e));
                      }
                    }}
                  >
                    {tipo === "backup" ? "Verificar backup" : "Revalidar"}
                  </Button>
                ))}
            </details>
          ))}
      </section>
    </>
  );
}
