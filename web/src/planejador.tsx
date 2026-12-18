import { ValidacaoBackup } from "./validacaoBackup";
import { useState } from "react";
import {
  Alert,
  Button,
  LinearProgress,
  MenuItem,
  Stack,
  TextField,
  Typography,
  Divider,
  Accordion,
  AccordionSummary,
  AccordionDetails,
} from "@mui/material";
import { ChevronDown } from "lucide-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { data, type Op } from "./api";
import { Confirmar, Estado } from "./comum";
import { local, resultado } from "./desktop";

type Plano = {
  ID: string;
  Nome: string;
  SHA256: string;
  Formato: string;
  Origem: string;
  Destino: string;
  VersaoOrigem: string;
  VersaoDestino: string;
  Titulo: string;
  Preferencia: string;
  Aprovado: string | null;
  BytesBackup: number;
  BytesBanco: number;
  Livre: number;
  Necessario: number;
  Etapas: string[];
  Simulacao: string[];
  Riscos: string[];
  Bloqueios: string[];
  Recuperacao: string;
};
const mib = (v: number) =>
  (v / 1048576).toLocaleString("pt-BR", { maximumFractionDigits: 2 }) + " MiB";

export function Planejador({
  id,
  itens,
  preferencia,
  preparar,
  bloqueado,
}: {
  id: string;
  itens: Op[];
  preferencia: string;
  preparar: boolean;
  bloqueado: boolean;
}) {
  const [frase, digitar] = useState("");
  const cache = useQueryClient();
  const [escolha, selecionar] = useState("");
  const historico = itens.filter(
    (x) =>
      x.Destino === id && ["plano-backup", "aprovar-backup"].includes(x.Tipo),
  );
  const atual = historico[0];
  const planos = historico.filter(
    (x) => x.Tipo === "plano-backup" && x.Estado === "Completed",
  );
  const op = planos.find((x) => x.ID === escolha) || planos[0];
  const consulta = useQuery({
    queryKey: [
      "plano-backup",
      op?.ID,
      historico.find(
        (x) => x.Tipo === "aprovar-backup" && x.Estado === "Completed",
      )?.ID,
    ],
    enabled: !!op,
    queryFn: () => resultado<Plano>(local().PlanoBackup(op.ID)),
  });
  const p = consulta.data;
  const execucoes = itens.filter(
    (x) => x.Tipo === "executar-backup" && x.Destino === p?.ID,
  );
  const ultima = execucoes[0];
  const iniciar = useMutation({
    mutationFn: (plano: string) =>
      resultado(local().ExecutarBackup(plano, "EXECUTAR " + plano)),
    onSuccess: () => cache.invalidateQueries({ queryKey: ["studio"] }),
  });
  const parar = useMutation({
    mutationFn: (codigo: string) => resultado(local().Cancelar(codigo)),
  });
  const solicitar = useMutation({
    mutationFn: (plano: string) =>
      resultado(
        local().PlanejarBackup(
          id,
          plano,
          plano ? "APROVAR " + plano : preparar ? frase : "",
        ),
      ),
    onSuccess: async () => {
      digitar("");
      selecionar("");
      await cache.invalidateQueries({ queryKey: ["studio"] });
    },
  });
  const cancelar = useMutation({
    mutationFn: () => resultado(local().Cancelar(atual.ID)),
  });
  const ocupado = bloqueado || solicitar.isPending || !!(atual && !atual.Fim);
  const antigo =
    p && (op.ID !== planos[0]?.ID || preferencia !== p.Preferencia);
  return (
    <Stack spacing={1.5}>
      <Divider />
      <Typography variant="h3">Plano de atualização</Typography>
      <Typography variant="body2">
        A simulação verifica o arquivo, os ambientes e os recursos disponíveis.
        Salve mudanças na estratégia antes de gerar um plano. A simulação
        preserva os ambientes de origem e destino.
      </Typography>
      {preparar && (
        <>
          <Alert severity="warning">
            Confirme que revisou as dependências e que os OIDs não são usados. O
            ensaio executará o backup em cópias temporárias, descartará os OIDs
            de sistema na cópia e tentará restaurar no ambiente de teste. Use
            apenas backups confiáveis. A execução no destino ainda exigirá
            aprovação separada.
          </Alert>
          <TextField
            label="Autorizar preparação em cópias"
            helperText={"Digite PREPARAR " + id}
            value={frase}
            disabled={ocupado}
            onChange={(e) => digitar(e.target.value)}
          />
        </>
      )}
      <Button
        variant="contained"
        sx={{ alignSelf: "start" }}
        disabled={ocupado || (preparar && frase !== "PREPARAR " + id)}
        onClick={() => solicitar.mutate("")}
      >
        {preparar ? "Ensaiar correção e gerar plano" : "Gerar plano e simular"}
      </Button>
      {atual && !atual.Fim && (
        <>
          <LinearProgress />
          <Typography role="status">{atual.Eventos.at(-1)}</Typography>
          <Button
            disabled={cancelar.isPending}
            onClick={() => cancelar.mutate()}
          >
            Cancelar verificação do plano
          </Button>
        </>
      )}
      {atual?.Erro && (
        <Alert severity="warning">Última tentativa · {atual.Erro}</Alert>
      )}
      {(consulta.error || solicitar.error || cancelar.error) && (
        <Alert severity="error">
          {String(consulta.error || solicitar.error || cancelar.error)}
        </Alert>
      )}
      {op && (
        <TextField
          select
          label="Histórico de planos"
          value={op.ID}
          onChange={(e) => selecionar(e.target.value)}
        >
          {planos.map((o) => (
            <MenuItem key={o.ID} value={o.ID}>
              {data(o.Inicio)} · {o.ID}
            </MenuItem>
          ))}
        </TextField>
      )}
      {consulta.isLoading && <LinearProgress />}
      {p && (
        <>
          <Typography variant="subtitle2">
            {p.Nome} · {p.Formato} · {p.Titulo}
          </Typography>
          <Typography variant="body2" sx={{ overflowWrap: "anywhere" }}>
            SHA-256 · {p.SHA256}
          </Typography>
          <Typography variant="body2">
            Origem {p.VersaoOrigem} · {p.Origem}
            <br />
            Destino {p.VersaoDestino} · {p.Destino}
          </Typography>
          <Typography variant="body2">
            Arquivo {p.BytesBackup.toLocaleString("pt-BR")} bytes · Banco{" "}
            {mib(p.BytesBanco)} · Reserva estimada {mib(p.Necessario)} · Livre
            na simulação {mib(p.Livre)}
          </Typography>
          <Typography variant="caption">
            Tempo e memória necessários sem estimativa confiável. Confira também
            os limites de armazenamento do ambiente.
          </Typography>
          <Typography variant="subtitle2">Resultado da simulação</Typography>
          {p.Simulacao.map((s) => (
            <Typography variant="body2" key={s}>
              {s}
            </Typography>
          ))}
          {p.Bloqueios.map((b) => (
            <Alert severity="error" key={b}>
              {b}
            </Alert>
          ))}
          <Typography variant="subtitle2">Etapas previstas</Typography>
          {p.Etapas.map((e, i) => (
            <Typography variant="body2" key={e}>
              {i + 1}. {e}
            </Typography>
          ))}
          <Accordion>
            <AccordionSummary expandIcon={<ChevronDown />}>
              Riscos e revisões ({p.Riscos.length})
            </AccordionSummary>
            <AccordionDetails>
              {p.Riscos.map((r, i) => (
                <Typography
                  key={i}
                  variant="body2"
                  sx={{ mb: 1, overflowWrap: "anywhere" }}
                >
                  {r}
                </Typography>
              ))}
            </AccordionDetails>
          </Accordion>
          <Typography variant="subtitle2">Recuperação</Typography>
          <Typography variant="body2">{p.Recuperacao}</Typography>
          {antigo && (
            <Alert severity="warning">
              Plano histórico. Confira a estratégia e o plano mais recente.
            </Alert>
          )}
          {p.Aprovado ? (
            <>
              <Alert severity="success">
                Plano aprovado em {data(p.Aprovado)}.
              </Alert>
              {!antigo &&
                (!ultima ||
                  ["Failed", "Cancelled"].includes(ultima.Estado)) && (
                  <Confirmar
                    key={p.ID}
                    titulo="Executar atualização"
                    frase={"EXECUTAR " + p.ID}
                    desativado={ocupado || iniciar.isPending}
                    acao={() => iniciar.mutateAsync(p.ID)}
                  >
                    {p.Nome} · {p.Titulo}. Origem {p.VersaoOrigem} · {p.Origem}.
                    Destino isolado {p.VersaoDestino} · {p.Destino}. A operação
                    grava no destino e pode executar código do backup. No fluxo
                    físico o cluster vazio será parado e substituído. Continue
                    somente com backup confiável. Interrupções após a reserva
                    exigem recriar o destino.
                  </Confirmar>
                )}
              {(iniciar.error || parar.error) && (
                <Alert severity="error">
                  {String(iniciar.error || parar.error)}
                </Alert>
              )}
              {execucoes.map((x) => (
                <Stack spacing={1} key={x.ID}>
                  <Typography variant="subtitle2">
                    Execução · {data(x.Inicio)} · {x.ID}
                  </Typography>
                  <Estado valor={x.Estado} />
                  {!x.Fim && (
                    <>
                      <LinearProgress />
                      <Typography role="status">{x.Eventos.at(-1)}</Typography>
                      <Button
                        color="error"
                        disabled={parar.isPending}
                        onClick={() => parar.mutate(x.ID)}
                      >
                        Cancelar execução
                      </Button>
                      <Typography variant="caption">
                        Após a reserva, cancelar interrompe o destino e exige
                        recuperação manual.
                      </Typography>
                    </>
                  )}
                  {x.Erro && <Alert severity="error">{x.Erro}</Alert>}
                  {x.Estado === "RecoveryRequired" && (
                    <Alert severity="warning">
                      Não retome esta execução. Confira o destino parcial e
                      prepare outro ambiente antes de repetir.
                    </Alert>
                  )}
                  {x.Estado === "Completed" && (
                    <ValidacaoBackup
                      execucao={x.ID}
                      itens={itens}
                      ocupado={ocupado}
                    />
                  )}
                  <Accordion>
                    <AccordionSummary expandIcon={<ChevronDown />}>
                      Etapas e registros
                    </AccordionSummary>
                    <AccordionDetails>
                      {x.Eventos.map((e, i) => (
                        <Typography variant="body2" key={i}>
                          {e}
                        </Typography>
                      ))}
                    </AccordionDetails>
                  </Accordion>
                </Stack>
              ))}
            </>
          ) : (
            !antigo &&
            !p.Bloqueios.length && (
              <Confirmar
                key={p.ID}
                titulo="Aprovar plano"
                frase={"APROVAR " + p.ID}
                desativado={ocupado}
                acao={() => solicitar.mutateAsync(p.ID)}
              >
                {p.Nome} · PostgreSQL {p.VersaoOrigem} → {p.VersaoDestino} ·{" "}
                {p.Titulo}. Destino isolado {p.Destino}. Confirme que revisou os{" "}
                {p.Riscos.length} riscos e o procedimento de recuperação. As
                verificações serão repetidas antes de registrar a aprovação.
                Nenhum upgrade será iniciado.
              </Confirmar>
            )
          )}
        </>
      )}
    </Stack>
  );
}
