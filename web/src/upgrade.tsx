import {
  Checkbox,
  FormControlLabel,
  TextField,
  MenuItem,
  Stepper,
  Step,
  StepLabel,
} from "@mui/material";
import { Expansivel } from "./comum";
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
  const [ocupado, ocupar] = useState(false),
    [a, origem] = useState(""),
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
  const bloqueado =
    !!p?.ID &&
    (!p.Verificacoes?.length ||
      p.Verificacoes.some(
        (x) => !["Compatible", "Warning"].includes(x.Resultado),
      ));
  function limpar() {
    abrir("");
    falhar("");
    confirmar(false);
    parar(false);
  }
  async function executar(tipo: string) {
    if (ocupado) return;
    ocupar(true);
    falhar("");
    confirmar(false);
    parar(false);
    try {
      const novo = await iniciar({ ...pedido, Tipo: tipo, Plano: p?.ID || "" });
      if (tipo === "inspecionar") ir("/operacoes/" + novo);
      else abrir(novo);
    } catch (e) {
      falhar(e instanceof Error ? e.message : String(e));
    } finally {
      ocupar(false);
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
        <Stepper
          activeStep={
            !a || !b || a === b
              ? 0
              : !p?.ID || bloqueado
                ? 1
                : op?.Tipo === "conferir" && op.Estado === "Completed"
                  ? 3
                  : 2
          }
          sx={{ mb: 3, overflowX: "auto" }}
        >
          {["Conexões", "Análise e plano", "Pré-requisitos", "Confirmação"].map(
            (t) => (
              <Step key={t}>
                <StepLabel error={bloqueado && t === "Análise e plano"}>
                  {t}
                </StepLabel>
              </Step>
            ),
          )}
        </Stepper>
        <h2>Origem e destino</h2>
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
                  desativado={ocupado}
                  erro={
                    a && b === a && i === 1
                      ? "Escolha um destino diferente."
                      : undefined
                  }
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
          <TextField
            select
            label="Estratégia"
            disabled={ocupado}
            value={modo}
            onChange={(e) => {
              limpar();
              estrategia(e.target.value);
            }}
          >
            <MenuItem value="logical">Lógica · dump e restore</MenuItem>
            <MenuItem value="physical">Física · pg_upgrade</MenuItem>
            <MenuItem disabled>Replicação lógica · planejada</MenuItem>
          </TextField>
          <Button
            disabled={ocupado || !a || !admin}
            onClick={() => executar("inspecionar")}
          >
            Inspecionar
          </Button>
          <Button
            disabled={
              ocupado ||
              !a ||
              !b ||
              a === b ||
              !admin ||
              (!!id && !op?.Fim && !q.error)
            }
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
        <Retorno q={q} />
        {(erro || op?.Erro) && (
          <Alert severity="error">{erro || op?.Erro}</Alert>
        )}
        {id && (
          <Link to={"/operacoes/" + id}>
            Acompanhar {op?.Tipo === "conferir" ? "verificação" : "análise"} ·{" "}
            {q.atual && <Estado valor={q.atual.Estado} />}
          </Link>
        )}
      </section>
      {p?.ID && (
        <section>
          <h2>
            Compatibilidade · {p.Origem.Versao} → {p.Destino.Versao}
          </h2>
          {p.Verificacoes?.map((x) => (
            <div className="linha" key={x.Item}>
              <b>{x.Item}</b>
              <span>{x.Detalhe}</span>
              <Estado valor={x.Resultado} />
            </div>
          ))}
          <h2>Backup e plano</h2>
          <p>{p.Backup}</p>
          <ol>
            {p.Etapas.map((x) => (
              <li key={x}>{x}</li>
            ))}
          </ol>
          <p>{p.Recuperacao}</p>
          <p>{p.Indisponibilidade}</p>
          {p.Riscos?.map((x) => (
            <p key={x}>{x}</p>
          ))}
          <p>
            <code>{p.ID}</code>
          </p>
          {!bloqueado ? (
            op?.Tipo === "conferir" && op.Estado === "Completed" ? (
              <>
                <FormControlLabel
                  control={
                    <Checkbox
                      checked={suspensas}
                      onChange={(e) => confirmar(e.target.checked)}
                    />
                  }
                  label="Escritas suspensas e backup externo verificado"
                />
                {modo === "physical" && (
                  <FormControlLabel
                    control={
                      <Checkbox
                        checked={parada}
                        onChange={(e) => parar(e.target.checked)}
                      />
                    }
                    label="Autorizo parar ambos os clusters"
                  />
                )}
                <Confirmar
                  titulo="Iniciar atualização"
                  perfis={[c.find((x) => x.ID === a), d]}
                  frase={d?.Nome || ""}
                  desativado={
                    ocupado || !suspensas || (modo === "physical" && !parada)
                  }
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
                    Plano {p.ID} · {p.Origem.Alias} {p.Origem.Versao} →{" "}
                    {p.Destino.Alias} {p.Destino.Versao} · {p.Estrategia}
                  </p>
                  <p>{p.Indisponibilidade}</p>
                  <p>{p.Backup}</p>
                  <p>{p.Riscos?.join(" ")}</p>
                </Confirmar>
              </>
            ) : (
              <Button loading={ocupado} onClick={() => executar("conferir")}>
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
        <TextField
          label="Filtrar histórico"
          sx={{ my: 2 }}
          fullWidth
          value={filtro}
          onChange={(e) => filtrar(e.target.value)}
          placeholder="Versão, estratégia, data ou estado"
        />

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
            <Expansivel
              key={x.ID}
              titulo={
                <>
                  {data(x.Inicio)} · {x.Plano.Origem.Alias} →{" "}
                  {x.Plano.Destino.Alias} · <Estado valor={x.Estado} />
                </>
              }
            >
              <pre>{JSON.stringify(x, null, 2)}</pre>
              {admin &&
                ["backup", "revalidar"].map((tipo) => (
                  <Button
                    key={tipo}
                    disabled={ocupado}
                    onClick={async () => {
                      ocupar(true);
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
                        falhar(e instanceof Error ? e.message : String(e));
                      } finally {
                        ocupar(false);
                      }
                    }}
                  >
                    {tipo === "backup" ? "Verificar backup" : "Revalidar"}
                  </Button>
                ))}
            </Expansivel>
          ))}
      </section>
    </>
  );
}
