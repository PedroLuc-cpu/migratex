import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import {
  TextField,
  MenuItem,
  Table,
  TableContainer,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "@mui/material";
import { Expansivel } from "./comum";
import { data } from "./api";
const regras = z.object({
  nome: z
    .string()
    .trim()
    .regex(
      /^[a-z][a-z0-9]*(?:(?:_|-|\s+)[a-z0-9]+)*$/i,
      "Comece com uma letra. Separe as palavras com espaço, hífen ou sublinhado.",
    ),
});
const acoes: Record<string, string> = {
  up: "Aplicar migration",
  down: "Reverter migration",
  baseline: "Registrar baseline",
  "repair-applied": "Marcar como aplicada",
  "repair-pending": "Marcar como revertida",
};
type Registro = {
  Nome: string;
  Versao: string;
  Estado: string;
  Origem: string;
  Inicio: string;
  TempoMS: number;
};
import { useState } from "react";
import { Button, Alert } from "@mui/material";
import { useNavigate } from "react-router-dom";
import { conexoes, consulta, api, iniciar } from "./api";
import { Perfil, Titulo, Retorno, Confirmar, Estado } from "./comum";
import { Codigo } from "./explorar";
type Item = {
  Nome: string;
  Versao: string;
  Estado: string;
  Checksum: string;
  ChecksumDown: string;
  Up?: string;
  Down?: string;
};
export default function Migracoes({ admin }: { admin: boolean }) {
  const [id, mudar] = useState(""),
    [msg, mostrar] = useState(""),
    [validando, validar] = useState(false),
    [erro, falha] = useState(""),
    [tipo, selecionar] = useState("up"),
    [versao, marcar] = useState("");
  const {
    register,
    handleSubmit,
    reset,
    formState: { errors, isSubmitting },
  } = useForm<z.infer<typeof regras>>({ resolver: zodResolver(regras) });
  const { ref, ...campo } = register("nome");
  const c = conexoes().data?.find((x) => x.ID === id),
    q = consulta<{ Itens: Item[]; Historico: Registro[]; Aviso: string }>(
      "migrations?id=" + id,
      !!id,
    ),
    ir = useNavigate();
  const alvo =
    tipo === "down"
      ? q.data?.Itens.filter((x) => x.Estado === "applied").at(-1)
      : q.data?.Itens.find(
          (x) => x.Estado === "pending" || x.Estado === "não confirmado",
        );
  const ajustes = !["up", "down"].includes(tipo);
  return (
    <>
      <Titulo
        nome="Migrations"
        descricao="Arquivos do projeto e histórico da conexão selecionada."
      />
      <section>
        <Perfil
          valor={id}
          mudar={(v) => {
            mudar(v);
            marcar("");
          }}
        />
        <Retorno q={q} />
        {admin && (
          <form
            className="acoes"
            onSubmit={handleSubmit(async ({ nome }) => {
              try {
                mostrar("");
                falha("");
                await api("migrations", { Nome: nome });
                reset();
                mostrar("Arquivos UP e DOWN criados.");
                if (id) await q.refetch();
              } catch (e) {
                falha(e instanceof Error ? e.message : String(e));
              }
            })}
          >
            <TextField
              label="Nome da migration"
              placeholder="criar_clientes"
              {...campo}
              inputRef={ref}
              disabled={isSubmitting}
              error={!!errors.nome}
              helperText={errors.nome?.message}
            />
            <Button loading={isSubmitting} type="submit">
              Criar par SQL
            </Button>
          </form>
        )}
        {msg && (
          <Alert severity="success" onClose={() => mostrar("")}>
            {msg}
          </Alert>
        )}
        {erro && <Alert severity="error">{erro}</Alert>}
        {q.data && (
          <>
            {q.data.Aviso && <Alert severity="warning">{q.data.Aviso}</Alert>}
            {q.data.Itens.map((x) => (
              <Expansivel
                key={x.Versao}
                titulo={
                  <>
                    {x.Versao} · {x.Nome}
                    <Estado valor={x.Estado} />
                  </>
                }
              >
                <code>SHA-256 {x.Checksum}</code>
                {x.Up && (
                  <>
                    <h3>UP</h3>
                    <Codigo texto={x.Up} />
                    <h3>DOWN</h3>
                    <Codigo texto={x.Down || ""} />
                  </>
                )}
              </Expansivel>
            ))}
            <Expansivel titulo="Histórico">
              {q.data.Historico?.length ? (
                <TableContainer>
                  <Table aria-label="Histórico">
                    <TableHead>
                      <TableRow>
                        {[
                          "Versão",
                          "Nome",
                          "Estado",
                          "Origem",
                          "Início",
                          "Duração",
                          "Registro",
                        ].map((t) => (
                          <TableCell key={t}>{t}</TableCell>
                        ))}
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      {q.data.Historico.map((x) => (
                        <TableRow hover key={x.Versao}>
                          <TableCell>{x.Versao}</TableCell>
                          <TableCell>{x.Nome}</TableCell>
                          <TableCell>
                            <Estado valor={x.Estado} />
                          </TableCell>
                          <TableCell>{x.Origem}</TableCell>
                          <TableCell>{data(x.Inicio)}</TableCell>
                          <TableCell>{x.TempoMS} ms</TableCell>
                          <TableCell>
                            <Expansivel titulo="Detalhes">
                              <pre>{JSON.stringify(x, null, 2)}</pre>
                            </Expansivel>
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </TableContainer>
              ) : (
                "Nenhuma migration registrada."
              )}
            </Expansivel>
            {admin && (
              <div className="acoes">
                <TextField
                  select
                  label="Operação"
                  value={tipo}
                  onChange={(e) => {
                    selecionar(e.target.value);
                    marcar("");
                  }}
                >
                  {Object.entries(acoes).map(([v, t]) => (
                    <MenuItem key={v} value={v}>
                      {t}
                    </MenuItem>
                  ))}
                </TextField>
                {ajustes && (
                  <TextField
                    label="Versão"
                    required
                    value={versao}
                    onChange={(e) => marcar(e.target.value)}
                    error={!!versao && !/^\d{14}$/.test(versao)}
                    helperText="14 dígitos · AAAAMMDDhhmmss"
                  />
                )}
                <Confirmar
                  key={[
                    tipo,
                    versao,
                    alvo?.Versao,
                    alvo?.Checksum,
                    alvo?.ChecksumDown,
                  ].join(":")}
                  titulo={acoes[tipo]}
                  perfis={[c]}
                  frase={c?.Nome || ""}
                  desativado={ajustes ? !/^\d{14}$/.test(versao) : !alvo}
                  acao={async () =>
                    ir(
                      "/operacoes/" +
                        (await iniciar({
                          Tipo: tipo,
                          Passos: 1,
                          Origem: id,
                          Versao: ajustes ? versao : alvo?.Versao,
                          Plano:
                            tipo === "down"
                              ? alvo?.ChecksumDown
                              : alvo?.Checksum,
                          Confirmacao: c?.Nome,
                        })),
                    )
                  }
                >
                  <Alert severity="warning">
                    {acoes[tipo]} · {versao || alvo?.Versao} · {c?.Banco}.{" "}
                    {ajustes
                      ? "Confirme que verificou o estado físico. O histórico será alterado sem executar SQL da migration."
                      : "Revise o arquivo antes de confirmar. O script pode excluir dados."}
                  </Alert>
                  {!ajustes && alvo && (
                    <>
                      <h3>
                        {alvo.Versao} · {alvo.Nome}
                      </h3>
                      <Codigo
                        texto={(tipo === "down" ? alvo.Down : alvo.Up) || ""}
                      />
                    </>
                  )}
                </Confirmar>
                <Button
                  loading={validando}
                  onClick={async () => {
                    validar(true);
                    try {
                      ir(
                        "/operacoes/" +
                          (await iniciar({ Tipo: "validar", Origem: id })),
                      );
                    } catch (e) {
                      falha(e instanceof Error ? e.message : String(e));
                    } finally {
                      validar(false);
                    }
                  }}
                >
                  Validar histórico
                </Button>
              </div>
            )}
          </>
        )}
      </section>
    </>
  );
}
