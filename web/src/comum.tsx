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
import { ChevronDown } from "lucide-react";
import {
  TextField,
  MenuItem,
  Accordion,
  AccordionSummary,
  AccordionDetails,
  Chip,
  Typography,
  Stack,
} from "@mui/material";
import { nomes, conexoes } from "./api";
export function Estado({ valor }: { valor: string }) {
  return (
    <Chip
      label={nomes[valor] || valor}
      color={
        /^(Disponível|Completed|Compatible|applied|Igual)$/.test(valor)
          ? "success"
          : /Failed|Falha|Recovery|dirty|divergente|Incompatible/.test(valor)
            ? "error"
            : /Warning|Revisão|Manual|pending/.test(valor)
              ? "warning"
              : /Running|Validating|Preparing/.test(valor)
                ? "info"
                : "default"
      }
    />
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
        <Typography variant="h1">{nome}</Typography>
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
    <LinearProgress aria-label="Carregando dados" />
  ) : null;
}
export function Perfil({
  valor,
  mudar,
  rotulo = "Conexão",
  erro,
  desativado,
}: {
  valor: string;
  mudar: (s: string) => void;
  rotulo?: string;
  erro?: string;
  desativado?: boolean;
}) {
  const q = conexoes();
  return (
    <TextField
      select
      label={rotulo}
      disabled={desativado}
      fullWidth
      error={!!erro || !!q.error}
      helperText={erro || q.error?.message}
      value={valor}
      onChange={(e) => mudar(e.target.value)}
    >
      <MenuItem value="">Selecione uma conexão</MenuItem>
      {q.data
        ?.filter(
          (c) =>
            !(
              (rotulo === "Origem" && c.Papel === "Destino") ||
              (rotulo === "Destino" && c.Papel === "Origem")
            ),
        )
        .map((c) => (
          <MenuItem key={c.ID} value={c.ID}>
            {c.Nome} · {c.Banco} · {c.Ambiente}
          </MenuItem>
        ))}
    </TextField>
  );
}
export function Confirmar({
  frase,
  titulo,
  acao,
  children,
  desativado = false,
  perfis = [],
}: {
  frase: string;
  titulo: string;
  acao: () => Promise<unknown>;
  children: ReactNode;
  desativado?: boolean;
  perfis?: (import("./api").Conexao | undefined)[];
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
        <DialogTitle>{titulo}?</DialogTitle>
        <DialogContent dividers>
          <Alert severity="warning">
            Operação de risco. Confira os dados antes de prosseguir.
          </Alert>
          {perfis.map(
            (c, i) =>
              c && (
                <Stack key={i} sx={{ mb: 1 }}>
                  <strong>
                    {perfis.length > 1 ? (i ? "Destino · " : "Origem · ") : ""}
                    {c.Nome} · {c.Ambiente}
                  </strong>
                  {c.Host}:{c.Porta} / {c.Banco} · {c.Esquema}
                </Stack>
              ),
          )}{" "}
          {children}
          <TextField
            fullWidth
            label="Frase de confirmação"
            sx={{ mt: 2 }}
            disabled={ativo}
            helperText={
              <>
                Digite <strong>{frase}</strong> para confirmar.
              </>
            }
            autoComplete="off"
            value={valor}
            onChange={(e) => mudar(e.target.value)}
          />
          {erro && <Alert severity="error">{erro}</Alert>}
        </DialogContent>
        <DialogActions>
          <Button disabled={ativo} onClick={() => abrir(false)}>
            Cancelar
          </Button>
          <Button
            variant="contained"
            color="error"
            loading={ativo}
            disabled={ativo || !frase || desativado || valor !== frase}
            onClick={async () => {
              ocupar(true);
              try {
                await acao();
                abrir(false);
              } catch (e) {
                falhou(e instanceof Error ? e.message : String(e));
              } finally {
                ocupar(false);
              }
            }}
          >
            {titulo}
          </Button>
        </DialogActions>
      </Dialog>
    </>
  );
}

export function Expansivel({
  titulo,
  children,
  aberto = false,
}: {
  titulo: ReactNode;
  children: ReactNode;
  aberto?: boolean;
}) {
  return (
    <Accordion
      defaultExpanded={aberto}
      slotProps={{ transition: { unmountOnExit: true } }}
    >
      <AccordionSummary expandIcon={<ChevronDown size={17} />}>
        <Stack
          component="span"
          direction="row"
          sx={{ alignItems: "center", gap: 1, flexWrap: "wrap" }}
        >
          {titulo}
        </Stack>
      </AccordionSummary>
      <AccordionDetails>{children}</AccordionDetails>
    </Accordion>
  );
}
