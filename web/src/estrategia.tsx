import { Planejador } from "./planejador";
import type { Op } from "./api";
import {
  Alert,
  Button,
  FormControlLabel,
  LinearProgress,
  Paper,
  Radio,
  RadioGroup,
  Stack,
  Typography,
} from "@mui/material";
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { local, resultado } from "./desktop";

export type Recomendacao = {
  Formato: string;
  Origem: string;
  Destino: string;
  Automatica: string;
  Escolha: string;
  Pendencias: string[];
  Alternativas: {
    Codigo: string;
    Titulo: string;
    Motivo: string;
    Elegivel: boolean;
  }[];
};
export function Estrategia({
  id,
  r,
  bloqueado,
  itens,
}: {
  itens: Op[];
  id: string;
  r?: Recomendacao;
  bloqueado: boolean;
}) {
  const cache = useQueryClient();
  const [valor, mudar] = useState(r?.Escolha || "auto");
  const salvar = useMutation({
    mutationFn: () => resultado<string>(local().EscolherEstrategia(id, valor)),
    onSuccess: () =>
      cache.invalidateQueries({ queryKey: ["riscos-backup", id] }),
  });
  if (!r)
    return (
      <Alert severity="info">
        Relatório anterior à seleção de estratégia. Analise novamente para obter
        uma recomendação.
      </Alert>
    );
  const titulo = (codigo: string) =>
    r.Alternativas.find((a) => a.Codigo === codigo)?.Titulo;
  return (
    <Paper variant="outlined" sx={{ p: 2 }}>
      <Stack spacing={1.5}>
        <Typography variant="h3">Estratégia de atualização</Typography>
        <Typography variant="body2">
          {r.Formato} · PostgreSQL {r.Origem} → {r.Destino}
        </Typography>
        {r.Automatica ? (
          <Alert severity="info">
            Recomendação · {titulo(r.Automatica)}. A escolha é uma preferência
            para avaliação posterior. Nenhum upgrade será iniciado.
          </Alert>
        ) : (
          <Alert severity="error">
            Nenhuma estratégia elegível. Confira os impedimentos e as
            ferramentas disponíveis.
          </Alert>
        )}
        {r.Pendencias.length > 0 && (
          <Stack spacing={0.5}>
            <Typography variant="subtitle2">
              Pendências antes do planejamento
            </Typography>
            {r.Pendencias.map((p, i) => (
              <Typography key={i} variant="body2">
                {p}
              </Typography>
            ))}
          </Stack>
        )}
        <RadioGroup
          aria-label="Estratégia de atualização"
          value={r.Automatica ? valor : ""}
          onChange={(e) => {
            mudar(e.target.value);
            salvar.reset();
          }}
        >
          {r.Automatica && (
            <FormControlLabel
              disabled={bloqueado || salvar.isPending}
              value="auto"
              control={<Radio />}
              label="Usar recomendação automática"
            />
          )}
          {r.Alternativas.map((a) => (
            <Stack key={a.Codigo} sx={{ mb: 1 }}>
              <FormControlLabel
                disabled={!a.Elegivel || bloqueado || salvar.isPending}
                value={a.Codigo}
                control={<Radio />}
                label={a.Titulo + (a.Elegivel ? "" : " · indisponível")}
              />
              <Typography variant="body2" color="text.secondary" sx={{ ml: 4 }}>
                {a.Motivo}
              </Typography>
            </Stack>
          ))}
        </RadioGroup>
        {r.Escolha && (
          <Typography role="status">
            Preferência salva ·{" "}
            {r.Escolha === "auto" ? "Automática" : titulo(r.Escolha)}
          </Typography>
        )}
        {r.Automatica && (
          <Button
            sx={{ alignSelf: "start" }}
            variant="outlined"
            disabled={
              bloqueado || salvar.isPending || valor === (r.Escolha || "auto")
            }
            onClick={() => salvar.mutate()}
          >
            Salvar estratégia
          </Button>
        )}
        {salvar.isPending && (
          <>
            <LinearProgress />
            <Typography role="status">
              Verificando ambientes e ferramentas…
            </Typography>
          </>
        )}
        {salvar.error && <Alert severity="error">{String(salvar.error)}</Alert>}
        {r.Automatica && (
          <Planejador
            id={id}
            itens={itens}
            preferencia={r.Escolha}
            bloqueado={
              bloqueado || salvar.isPending || valor !== (r.Escolha || "auto")
            }
          />
        )}
      </Stack>
    </Paper>
  );
}
