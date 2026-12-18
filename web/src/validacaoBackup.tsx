import { useState } from "react";
import {
  Accordion,
  AccordionDetails,
  AccordionSummary,
  Alert,
  Button,
  LinearProgress,
  Stack,
  Typography,
} from "@mui/material";
import { DataGrid } from "@mui/x-data-grid";
import { ChevronDown } from "lucide-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type Op, data } from "./api";
import { local, resultado } from "./desktop";

type Tabela = {
  Nome: string;
  Origem: number;
  Destino: number;
  Iguais: boolean;
};
type Relatorio = {
  Validacao: string;
  DuracaoExecucao: string;
  DuracaoValidacao: string;
  Resultado: {
    Estado: string;
    BancoOrigem: string;
    BancoDestino: string;
    BytesDestino: number;
    ObjetosOrigem: number;
    ObjetosDestino: number;
    RegistrosOrigem: number;
    RegistrosDestino: number;
    Tabelas: Tabela[] | null;
    Avisos: string[] | null;
    Divergencias: string[] | null;
  };
};
function RelatorioBackup({ id }: { id: string }) {
  const consulta = useQuery({
    queryKey: ["relatorio-final", id],
    queryFn: () => resultado<Relatorio>(local().RelatorioFinal(id)),
  });
  const salvar = useMutation({
    mutationFn: () =>
      local().Exportar(
        "validacao-" + id + ".json",
        JSON.stringify(consulta.data, null, 2),
      ),
  });
  const r = consulta.data,
    c = r?.Resultado;
  if (consulta.error)
    return <Alert severity="error">{consulta.error.message}</Alert>;
  if (!r || !c) return <LinearProgress />;
  const completo = c.Estado !== "RequiresManualIntervention";
  return (
    <Stack spacing={1}>
      <Alert
        severity={c.Estado === "CompletedWithWarnings" ? "warning" : "error"}
      >
        {!completo
          ? "Leitura incompleta"
          : c.Estado === "Failed"
            ? "Divergências detectadas"
            : "Validação concluída com ressalvas"}
      </Alert>
      {completo && (
        <>
          <Typography variant="body2">
            {c.BancoOrigem} → {c.BancoDestino} · {c.ObjetosOrigem} →{" "}
            {c.ObjetosDestino} objetos · {c.RegistrosOrigem} →{" "}
            {c.RegistrosDestino} registros nas tabelas comparadas ·{" "}
            {(c.BytesDestino / 1048576).toFixed(2)} MiB no destino
          </Typography>
          <Typography variant="caption">
            Execução em {r.DuracaoExecucao} · Validação em {r.DuracaoValidacao}{" "}
            · Comparação por SHA-256 do JSON ordenado, incluindo nulos e
            duplicatas.
          </Typography>
          {c.Tabelas?.length ? (
            <Stack sx={{ height: 320, minWidth: 0 }}>
              <DataGrid
                density="compact"
                rows={c.Tabelas}
                getRowId={(t) => t.Nome}
                columns={[
                  {
                    field: "Nome",
                    headerName: "Tabela",
                    flex: 1,
                    minWidth: 160,
                  },
                  { field: "Origem", type: "number" },
                  { field: "Destino", type: "number" },
                  {
                    field: "Iguais",
                    headerName: "Conteúdo",
                    valueFormatter: (v: boolean) => (v ? "Igual" : "Diferente"),
                  },
                ]}
              />
            </Stack>
          ) : (
            <Alert severity="info">Nenhuma tabela comum para comparar.</Alert>
          )}
        </>
      )}
      {[...(c.Divergencias || []), ...(c.Avisos || [])]
        .slice(0, 30)
        .map((v, i) => (
          <Typography variant="body2" key={i}>
            {v}
          </Typography>
        ))}
      <Button onClick={() => salvar.mutate()} disabled={salvar.isPending}>
        Salvar relatório completo em JSON
      </Button>
      {salvar.error && <Alert severity="error">{salvar.error.message}</Alert>}
      {salvar.data && <Alert severity="success">Relatório salvo.</Alert>}
    </Stack>
  );
}
export function ValidacaoBackup({
  execucao,
  itens,
  ocupado,
}: {
  execucao: string;
  itens: Op[];
  ocupado: boolean;
}) {
  const cache = useQueryClient();
  const [aberto, abrir] = useState("");
  const historico = itens.filter(
    (o) =>
      o.Destino === execucao &&
      ["validar-backup", "exportar-backup"].includes(o.Tipo),
  );
  const ultimo = historico[0];
  const iniciar = useMutation({
    mutationFn: (exportar: boolean) =>
      resultado<Op | null>(local().ValidarBackup(execucao, exportar)),
    onSuccess: (o) => {
      if (o) abrir("");
      return cache.invalidateQueries({ queryKey: ["studio"] });
    },
  });
  const cancelar = useMutation({
    mutationFn: (id: string) => resultado(local().Cancelar(id)),
  });
  return (
    <Stack spacing={1}>
      <Typography variant="subtitle2">
        Atualização executada. Validação e exportação
      </Typography>
      <Typography variant="body2">
        Mantenha os dois ambientes ativos e sem alterações. A comparação lê e
        ordena todas as linhas das tabelas comuns. Exportar repete a validação
        antes de criar um arquivo Custom sem criptografia. Escolha uma pasta
        protegida.
      </Typography>
      <Stack direction="row" sx={{ flexWrap: "wrap", gap: 1 }}>
        <Button
          variant="outlined"
          disabled={ocupado || iniciar.isPending}
          onClick={() => iniciar.mutate(false)}
        >
          Validar atualização
        </Button>
        {ultimo?.Estado === "CompletedWithWarnings" && (
          <Button
            disabled={ocupado || iniciar.isPending}
            onClick={() => iniciar.mutate(true)}
          >
            Exportar banco atualizado
          </Button>
        )}
      </Stack>
      {(iniciar.error || cancelar.error) && (
        <Alert severity="error">
          {(iniciar.error || cancelar.error)?.message}
        </Alert>
      )}
      {historico.map((o) => (
        <Accordion
          key={o.ID}
          expanded={(aberto || ultimo.ID) === o.ID}
          onChange={(_, v) => abrir(v ? o.ID : "-")}
        >
          <AccordionSummary expandIcon={<ChevronDown />}>
            {o.Tipo === "validar-backup" ? "Validação" : "Exportação"} ·{" "}
            {data(o.Inicio)} · {o.Estado}
          </AccordionSummary>
          <AccordionDetails>
            <Stack spacing={1}>
              {!o.Fim && (
                <>
                  <LinearProgress />
                  <Button
                    disabled={cancelar.isPending}
                    onClick={() => cancelar.mutate(o.ID)}
                  >
                    Cancelar
                  </Button>
                </>
              )}
              {o.Erro && <Alert severity="error">{o.Erro}</Alert>}
              {o.Eventos.slice(-4).map((v, i) => (
                <Typography variant="caption" key={i}>
                  {v}
                </Typography>
              ))}
              {o.Fim &&
                o.Eventos.some((e) => e.startsWith("Relatório salvo")) &&
                (aberto || ultimo.ID) === o.ID && <RelatorioBackup id={o.ID} />}
            </Stack>
          </AccordionDetails>
        </Accordion>
      ))}
    </Stack>
  );
}
