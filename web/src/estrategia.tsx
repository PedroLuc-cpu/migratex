import { Planejador } from "./planejador";
import type { Op } from "./api";
import {
  Alert,
  Accordion,
  AccordionSummary,
  AccordionDetails,
  TextField,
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
  Correcao?: {
    Tabelas: string[];
    Dependencias: string[];
    Indicios: string[];
  } | null;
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
  const [busca, buscar] = useState("");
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
        {r.Correcao && (
          <>
            <Alert severity="warning">
              {r.Correcao.Tabelas.length} tabelas usam OIDs de sistema. A
              restauração direta continua bloqueada. Verifique consultas
              externas, SQL dinâmico e integrações. Se usam esses valores,
              preserve-os em coluna explícita antes de migrar e confira se o
              backup contém os valores originais.
            </Alert>
            {!!r.Correcao.Dependencias?.length && (
              <Alert severity="error">
                Remoção bloqueada por dependência, herança ou objeto especial.
                <Typography
                  component="pre"
                  sx={{
                    whiteSpace: "pre-wrap",
                    maxHeight: 180,
                    overflow: "auto",
                  }}
                >
                  {r.Correcao.Dependencias.join("\n")}
                </Typography>
              </Alert>
            )}
            {!!r.Correcao.Indicios?.length && (
              <Alert severity="warning">
                Rotinas com a palavra oid · indícios para revisão manual, sem
                confirmação de dependência
                <Typography
                  component="pre"
                  sx={{
                    whiteSpace: "pre-wrap",
                    maxHeight: 180,
                    overflow: "auto",
                  }}
                >
                  {r.Correcao.Indicios.join("\n")}
                </Typography>
              </Alert>
            )}
            <Accordion>
              <AccordionSummary>
                Revisar tabelas e SQL proposto · {r.Correcao.Tabelas.length}
              </AccordionSummary>
              <AccordionDetails>
                <TextField
                  size="small"
                  label="Filtrar tabelas"
                  value={busca}
                  onChange={(e) => buscar(e.target.value)}
                />
                <Typography variant="body2">
                  Apenas para revisão. O filtro não altera o escopo. A correção
                  é transacional e abrange todas as tabelas da cópia.
                </Typography>
                <Typography
                  component="pre"
                  tabIndex={0}
                  sx={{
                    fontFamily: "monospace",
                    overflow: "auto",
                    maxHeight: 260,
                  }}
                >
                  {r.Correcao.Tabelas.filter((t) =>
                    t.toLowerCase().includes(busca.toLowerCase()),
                  )
                    .map((t) => "ALTER TABLE ONLY " + t + " SET WITHOUT OIDS;")
                    .join("\n") || "Nenhuma tabela encontrada"}
                </Typography>
              </AccordionDetails>
            </Accordion>
          </>
        )}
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
            preparar={r.Automatica === "preparar-oids"}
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
