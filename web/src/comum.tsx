import { useState, type ReactNode } from "react";
import {
  Alert,
  Button,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  LinearProgress,
} from "@mui/material";
import { nomes, conexoes } from "./api";
export function Estado({ valor }: { valor: string }) {
  return (
    <span
      className={
        "estado " +
        (/^(Disponível|Completed|Compatible|applied|Igual)$/.test(valor)
          ? "ok"
          : /Failed|Falha|Recovery|dirty|divergente|Incompatible/.test(valor)
            ? "ruim"
            : /Warning|Revisão|Manual|pending/.test(valor)
              ? "atencao"
              : "")
      }
    >
      {nomes[valor] || valor}
    </span>
  );
}
export function Titulo({
  nome,
  descricao,
  children,
}: {
  nome: string;
  descricao: string;
  children?: ReactNode;
}) {
  return (
    <div className="titulo">
      <div>
        <h1>{nome}</h1>
        <p>{descricao}</p>
      </div>
      {children}
    </div>
  );
}
export function Retorno({
  q,
}: {
  q: { error: Error | null; isFetching: boolean };
}) {
  return q.error ? (
    <Alert severity="error">{q.error.message}</Alert>
  ) : q.isFetching ? (
    <LinearProgress />
  ) : null;
}
export function Perfil({
  valor,
  mudar,
  rotulo = "Conexão",
}: {
  valor: string;
  mudar: (s: string) => void;
  rotulo?: string;
}) {
  const q = conexoes();
  return (
    <label>
      {rotulo}
      <select value={valor} onChange={(e) => mudar(e.target.value)}>
        <option value="">Selecione uma conexão</option>
        {q.data
          ?.filter(
            (c) =>
              !(
                (rotulo === "Origem" && c.Papel === "Destino") ||
                (rotulo === "Destino" && c.Papel === "Origem")
              ),
          )
          .map((c) => (
            <option key={c.ID} value={c.ID}>
              {c.Nome} · {c.Banco}
            </option>
          ))}
      </select>
    </label>
  );
}
export function Confirmar({
  frase,
  titulo,
  acao,
  children,
  desativado = false,
}: {
  frase: string;
  titulo: string;
  acao: () => Promise<unknown>;
  children: ReactNode;
  desativado?: boolean;
}) {
  const [aberto, abrir] = useState(false),
    [valor, mudar] = useState(""),
    [erro, falhou] = useState(""),
    [ativo, ocupar] = useState(false);
  return (
    <>
      <Button
        variant="outlined"
        disabled={!frase || desativado}
        onClick={() => {
          mudar("");
          falhou("");
          abrir(true);
        }}
      >
        {titulo}
      </Button>
      <Dialog open={aberto} onClose={() => !ativo && abrir(false)}>
        <DialogTitle>{titulo}</DialogTitle>
        <DialogContent>
          {children}
          <label>
            Digite {frase} para confirmar
            <input
              autoComplete="off"
              value={valor}
              onChange={(e) => mudar(e.target.value)}
            />
          </label>
          {erro && <Alert severity="error">{erro}</Alert>}
        </DialogContent>
        <DialogActions>
          <Button disabled={ativo} onClick={() => abrir(false)}>
            Cancelar
          </Button>
          <Button
            variant="contained"
            color="error"
            disabled={ativo || valor !== frase}
            onClick={async () => {
              ocupar(true);
              try {
                await acao();
                abrir(false);
              } catch (e) {
                falhou(String(e));
              } finally {
                ocupar(false);
              }
            }}
          >
            Confirmar
          </Button>
        </DialogActions>
      </Dialog>
    </>
  );
}
