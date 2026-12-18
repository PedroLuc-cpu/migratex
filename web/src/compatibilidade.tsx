import { Estrategia, type Recomendacao } from "./estrategia";
import { useState } from "react";
import {
  Alert,
  Button,
  LinearProgress,
  MenuItem,
  Stack,
  TextField,
  Typography,
} from "@mui/material";
import {
  useIsFetching,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { local, resultado } from "./desktop";
import { data, type Op } from "./api";

const niveis = {
  Compatible: "Compatível",
  Warning: "Atenção",
  ManualInterventionRequired: "Revisão necessária",
  Incompatible: "Incompatível",
} as const;
type Nivel = keyof typeof niveis;
type Relatorio = {
  Estrategia?: Recomendacao;
  Origem: string;
  Destino: string;
  Analise: string;
  Data: string;
  Estado: Nivel;
  Verificacoes: { Item: string; Detalhe: string; Resultado: Nivel }[];
};

export function Compatibilidade({
  id,
  itens,
  ocupado,
}: {
  id: string;
  itens: Op[];
  ocupado: boolean;
}) {
  const verificando = useIsFetching({ queryKey: ["estado-ambiente"] }) > 0;
  const cache = useQueryClient();
  const [selecionado, selecionar] = useState("");
  const [nivel, filtrar] = useState("");
  const historico = itens.filter((o) => o.Tipo === "compatibilidade-backup");
  const atual = historico[0];
  const prontos = historico.filter((o) => o.Estado === "Completed");
  const op = prontos.find((x) => x.ID === selecionado) || prontos[0];
  const consultar = useQuery({
    queryKey: ["riscos-backup", op?.ID],
    enabled: !!op,
    queryFn: () => resultado<Relatorio>(local().RiscosBackup(op.ID)),
  });
  const executar = useMutation({
    mutationFn: (cancelar: boolean) =>
      resultado(
        cancelar ? local().Cancelar(atual.ID) : local().CompararAmbientes(id),
      ),
    onSuccess: async () => {
      selecionar("");
      filtrar("");
      await cache.invalidateQueries({ queryKey: ["studio"] });
    },
  });
  const r = consultar.data;
  const lista = r?.Verificacoes.filter((v) => !nivel || v.Resultado === nivel);
  const ultimo = (tipo: string) =>
    itens.find((o) => o.Tipo === tipo && o.Estado === "Completed")?.ID;
  return (
    <Stack spacing={2}>
      <Typography variant="h2">Compatibilidade entre ambientes</Typography>
      <Typography>
        Inicie os dois ambientes para consultar os catálogos em modo somente
        leitura. O relatório registra as condições observadas no momento da
        análise.
      </Typography>
      <Stack direction="row" spacing={1}>
        {atual && !atual.Fim ? (
          <Button
            disabled={executar.isPending}
            onClick={() => executar.mutate(true)}
          >
            Cancelar verificação
          </Button>
        ) : (
          <Button
            variant="contained"
            disabled={verificando || ocupado || executar.isPending}
            onClick={() => executar.mutate(false)}
          >
            Analisar compatibilidade
          </Button>
        )}
      </Stack>
      {atual && !atual.Fim && (
        <>
          <LinearProgress />
          <Typography role="status">{atual.Eventos.at(-1)}</Typography>
        </>
      )}
      {atual?.Erro && (
        <Alert severity="warning">Última tentativa · {atual.Erro}</Alert>
      )}
      {(executar.error || consultar.error) && (
        <Alert severity="error">
          {String(executar.error || consultar.error)}
        </Alert>
      )}
      {op && (
        <TextField
          select
          label="Histórico de compatibilidade"
          value={op.ID}
          onChange={(e) => {
            selecionar(e.target.value);
            filtrar("");
          }}
        >
          {prontos.map((o) => (
            <MenuItem key={o.ID} value={o.ID}>
              {data(o.Inicio)} · {o.Destino}
            </MenuItem>
          ))}
        </TextField>
      )}
      {consultar.isLoading && <LinearProgress />}
      {r && (
        <>
          <Alert severity={r.Estado === "Incompatible" ? "error" : "warning"}>
            {r.Estrategia?.Automatica === "preparar-oids"
              ? "A restauração direta é incompatível. Revise a preparação em cópias antes de gerar o plano."
              : "Resultado · " +
                niveis[r.Estado] +
                ". Esta avaliação não autoriza um upgrade."}
          </Alert>
          <Typography variant="caption">
            Origem {r.Origem} · Destino {r.Destino} · Inventário {r.Analise}
          </Typography>
          {(ultimo("ambiente-origem") !== r.Origem ||
            ultimo("ambiente-destino") !== r.Destino ||
            ultimo("analisar-backup") !== r.Analise) && (
            <Alert severity="warning">
              Há um ambiente ou inventário mais recente. Refaça a análise.
            </Alert>
          )}
          <Estrategia
            key={op.ID}
            id={op.ID}
            r={r.Estrategia}
            itens={itens}
            bloqueado={
              verificando ||
              ocupado ||
              op.ID !== atual.ID ||
              ultimo("ambiente-origem") !== r.Origem ||
              ultimo("ambiente-destino") !== r.Destino ||
              ultimo("analisar-backup") !== r.Analise
            }
          />
          <TextField
            select
            label="Filtrar verificações"
            value={nivel}
            onChange={(e) => filtrar(e.target.value)}
            slotProps={{
              select: { displayEmpty: true },
              inputLabel: { shrink: true },
            }}
          >
            <MenuItem value="">Todas ({r.Verificacoes.length})</MenuItem>
            {Object.entries(niveis).map(([k, n]) => (
              <MenuItem key={k} value={k}>
                {n} ({r.Verificacoes.filter((x) => x.Resultado === k).length})
              </MenuItem>
            ))}
          </TextField>
          {!lista?.length && (
            <Typography>Nenhuma verificação com este resultado.</Typography>
          )}
          {lista?.map((v) => (
            <Stack
              key={v.Item}
              sx={{
                borderBottom: 1,
                borderColor: "divider",
                pb: 1,
                overflowWrap: "anywhere",
              }}
            >
              <Typography
                variant="subtitle2"
                color={
                  v.Resultado === "Incompatible" ? "error" : "text.primary"
                }
              >
                {v.Item} · {niveis[v.Resultado]}
              </Typography>
              <Typography variant="body2">{v.Detalhe}</Typography>
            </Stack>
          ))}
        </>
      )}
    </Stack>
  );
}
