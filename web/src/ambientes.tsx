import { Compatibilidade } from "./compatibilidade";
import { useState } from "react";
import {
  Alert,
  Button,
  LinearProgress,
  MenuItem,
  Paper,
  Stack,
  TextField,
  Typography,
} from "@mui/material";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { local, resultado } from "./desktop";
import type { Op } from "./api";
import { Confirmar, Estado } from "./comum";

type Versao = { Serie: string; Imagem: string; Suporte: string };
type Props = {
  id: string;
  backup: { Formato: string; Versao: string; Validacao: string; Nome: string };
  ocupado: boolean;
  itens: Op[];
};

function Controle({ op, ocupado }: { op: Op; ocupado: boolean }) {
  const cache = useQueryClient();
  const chave = ["estado-ambiente", op.ID];
  const consultar = (Acao: string) =>
    resultado<string>(
      local().Inspecionar(op.ID, {
        Acao,
        Confirmacao: Acao === "remover" ? op.ID : "",
        Tempo: 60,
      }),
    );
  const q = useQuery({
    queryKey: chave,
    queryFn: () => consultar("estado"),
    enabled: !ocupado,
    staleTime: 30000,
    refetchOnMount: "always",
    retry: false,
    refetchOnWindowFocus: false,
  });
  const m = useMutation({
    mutationFn: consultar,
    onSuccess: (v) => cache.setQueryData(chave, v),
  });
  const bloqueado = ocupado || q.isFetching || m.isPending;
  return (
    <Stack spacing={1}>
      <Typography variant="caption">
        {op.Eventos.find((e) => e.startsWith("PostgreSQL "))?.split(" · ")[0] ||
          "PostgreSQL " + op.Destino}{" "}
        · {op.ID}
      </Typography>
      <Stack
        direction="row"
        sx={{ gap: 1, flexWrap: "wrap", alignItems: "center" }}
      >
        {q.data && <Estado valor={q.data} />}
        {q.data !== "Removed" && (
          <>
            <Button disabled={bloqueado} onClick={() => void q.refetch()}>
              Verificar
            </Button>
            <Button
              disabled={bloqueado}
              onClick={() =>
                m.mutate(q.data === "Available" ? "parar" : "iniciar")
              }
            >
              {q.data === "Available" ? "Parar" : "Iniciar"}
            </Button>
            <Confirmar
              titulo="Remover ambiente"
              frase={op.ID}
              desativado={bloqueado}
              acao={() => m.mutateAsync("remover")}
            >
              Apaga o contêiner de {op.Tipo.slice(9)} PostgreSQL {op.Destino} e
              seu volume local. O arquivo original será preservado.
            </Confirmar>
          </>
        )}
      </Stack>
      {(q.isFetching || m.isPending) && <LinearProgress />}
      {(q.error || m.error) && (
        <Alert severity="error">{String(q.error || m.error)}</Alert>
      )}
    </Stack>
  );
}

function Painel({
  papel,
  versoes,
  id,
  backup,
  ocupado,
  itens,
}: Props & { papel: string; versoes: Versao[] }) {
  const fisico =
    backup.Formato === "PGDATA" && ["17", "18"].includes(backup.Versao);
  const origem = papel === "origem";
  const cache = useQueryClient();
  const detectada = origem
    ? backup.Versao?.split(".")
        .slice(0, backup.Versao.startsWith("9.") ? 2 : 1)
        .join(".")
    : "";
  const [escolha, escolher] = useState("");
  const serie = detectada || escolha;
  const op = itens.find(
    (o) =>
      o.Tipo === "ambiente-" + papel &&
      ["Completed", "RecoveryRequired"].includes(o.Estado),
  );
  const v = versoes.find((x) => x.Serie === serie);
  const acao = v && !v.Imagem ? "baixar" : papel;
  const frase = [acao, serie, id].join(" ");
  return (
    <Paper variant="outlined" sx={{ p: 2, flex: 1, minWidth: 0 }}>
      <Stack spacing={2}>
        <Typography variant="h3">
          {origem ? "Origem · cópia restaurada" : "Destino · banco vazio"}
        </Typography>
        {op && <Controle op={op} ocupado={ocupado} />}
        {origem &&
        !fisico &&
        !["Valid", "Warning"].includes(backup.Validacao) ? (
          <Alert severity="warning">
            Restauração automática bloqueada para este formato. Revise o
            diagnóstico da importação.
          </Alert>
        ) : (
          <>
            <TextField
              select
              label={"Série de " + papel}
              value={v ? serie : ""}
              disabled={ocupado || !!detectada}
              onChange={(e) => escolher(e.target.value)}
              helperText={
                detectada
                  ? "Série identificada no backup"
                  : origem
                    ? "Versão desconhecida. Confirme a série original antes de restaurar."
                    : "Selecione a série desejada a partir da 17."
              }
            >
              {versoes
                .filter((x) => origem || Number(x.Serie) >= 17)
                .map((x) => (
                  <MenuItem key={x.Serie} value={x.Serie}>
                    PostgreSQL {x.Serie} · {x.Imagem || "Requer download"}
                  </MenuItem>
                ))}
            </TextField>
            {detectada && !v && (
              <Alert severity="warning">
                Série {detectada} indisponível no catálogo local.
              </Alert>
            )}
            {v && (
              <>
                <Typography variant="body2">{v.Suporte}</Typography>
                <Confirmar
                  key={frase}
                  titulo={
                    acao === "baixar"
                      ? "Baixar PostgreSQL " + serie
                      : origem
                        ? "Restaurar origem"
                        : "Criar destino vazio"
                  }
                  frase={frase}
                  desativado={ocupado}
                  acao={async () => {
                    await resultado(
                      local().PrepararAmbiente(id, acao, serie, frase),
                    );
                    await cache.invalidateQueries({ queryKey: ["studio"] });
                  }}
                >
                  {acao === "baixar"
                    ? "Baixar docker.io/library/postgres:" +
                      serie +
                      " para o Docker local. A criação exige outra confirmação."
                    : origem
                      ? fisico
                        ? "Recuperar cópia privada de " +
                          backup.Nome +
                          " com WAL local. Requer pg_basebackup 17 ou 18 integral com manifesto, sem tablespaces externos. Continue apenas se confia na origem."
                        : "Restaurar " +
                          backup.Nome +
                          " em " +
                          v.Imagem +
                          ". O dump pode executar código. Continue apenas se confia na procedência. Proprietários e permissões são omitidos nos arquivos pg_restore."
                      : "Inicializar " +
                        v.Imagem +
                        " sem copiar dados da origem."}
                </Confirmar>
              </>
            )}
          </>
        )}
      </Stack>
    </Paper>
  );
}

export function Ambientes(props: Props) {
  const pronto = props.itens.some(
    (o) => o.Tipo === "analisar-backup" && o.Estado === "Completed",
  );
  const op = props.itens.find((o) => o.Tipo.startsWith("ambiente-"));
  const q = useQuery({
    queryKey: [
      "versoes-postgres",
      op?.Tipo === "ambiente-baixar" ? op.Fim : null,
    ],
    queryFn: () => resultado<Versao[]>(local().VersoesPostgres()),
    enabled: pronto,
    retry: false,
  });
  const cancelar = useMutation({
    mutationFn: (id: string) => resultado(local().Cancelar(id)),
  });
  return (
    <Stack component="section" spacing={2}>
      <Typography variant="h2">Ambientes PostgreSQL</Typography>
      {!pronto ? (
        <Alert severity="info">
          Conclua uma análise para preparar os ambientes.
        </Alert>
      ) : (
        <>
          <Typography>
            Docker local sem rede ou portas públicas. Cada volume permanece até
            a remoção manual. Remova o ambiente anterior antes de criar outro do
            mesmo papel.
          </Typography>
          <Button
            sx={{ alignSelf: "start" }}
            onClick={() => void q.refetch()}
            disabled={q.isFetching || props.ocupado}
          >
            Atualizar imagens locais
          </Button>
          {q.isFetching && <LinearProgress />}
          {q.error && <Alert severity="error">{String(q.error)}</Alert>}
          {op && (
            <Stack spacing={1}>
              <Typography>
                {op.Tipo.slice(9)} · PostgreSQL {op.Destino} ·{" "}
                {op.Eventos.at(-1)}
              </Typography>
              {op.Erro && <Alert severity="error">{op.Erro}</Alert>}
              {!op.Fim && (
                <>
                  <LinearProgress />
                  <Button
                    disabled={cancelar.isPending}
                    onClick={() => cancelar.mutate(op.ID)}
                  >
                    Cancelar preparação
                  </Button>
                </>
              )}
              {cancelar.error && (
                <Alert severity="error">{String(cancelar.error)}</Alert>
              )}
            </Stack>
          )}
          <Stack direction={{ xs: "column", lg: "row" }} spacing={2}>
            {["origem", "destino"].map((papel) => (
              <Painel
                key={papel}
                {...props}
                papel={papel}
                versoes={q.data || []}
              />
            ))}
          </Stack>
          <Compatibilidade
            id={props.id}
            itens={props.itens}
            ocupado={props.ocupado}
          />
        </>
      )}
    </Stack>
  );
}
