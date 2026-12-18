import { useEffect, useState } from "react";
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
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { local, resultado } from "./desktop";
import type { Op } from "./api";

type Pacote = { Serie: string; Imagem: string; Suporte: string };
type Modo = { Nativo: boolean; Disponivel: boolean };
export function AjustesPostgres() {
  const cache = useQueryClient();
  const lista = useQuery({
    queryKey: ["studio"],
    queryFn: () => resultado<Op[]>(local().ListaStudio()),
  });
  useEffect(() => {
    const fechar = [
      "OperationStarted",
      "OperationProgress",
      "OperationCompleted",
      "OperationFailed",
      "OperationCancelled",
    ].map((e) =>
      window.runtime.EventsOn(e, (o) => {
        void cache.invalidateQueries({ queryKey: ["studio"] });
        if (o.Tipo === "ambiente-baixar" && o.Fim)
          void cache.invalidateQueries({ queryKey: ["versoes-postgres"] });
      }),
    );
    return () => fechar.forEach((fn) => fn());
  }, [cache]);
  return (
    <Runtimes
      itens={lista.data || []}
      ocupado={!!lista.data?.some((o) => !o.Fim)}
    />
  );
}
export function Runtimes({
  itens,
  ocupado,
}: {
  itens: Op[];
  ocupado: boolean;
}) {
  const cache = useQueryClient();
  const [serie, escolher] = useState("18");
  const modo = useQuery({
    queryKey: ["runtime"],
    queryFn: () => resultado<Modo>(local().Runtimes()),
  });
  const nativo = modo.data?.Nativo;
  const op = itens.find((o) => o.Tipo === "ambiente-baixar");
  const versoes = useQuery({
    queryKey: ["versoes-postgres", "nativo", op?.Fim, op?.ID],
    enabled: !!nativo,
    queryFn: () => resultado<Pacote[]>(local().VersoesPostgres()),
  });
  const selecionado = versoes.data?.find((v) => v.Serie === serie);
  const acao = useMutation({
    mutationFn: (tipo: string) =>
      tipo === "cancelar"
        ? resultado(local().Cancelar(op!.ID))
        : tipo === "modo"
          ? resultado(local().ModoPostgres(nativo))
          : resultado(local().InstalarPostgres(serie, tipo === "zip")),
    onSuccess: async () => {
      await cache.invalidateQueries({ queryKey: ["runtime"] });
      await cache.invalidateQueries({ queryKey: ["versoes-postgres"] });
      await cache.invalidateQueries({ queryKey: ["studio"] });
    },
  });
  if (modo.error) return <Alert severity="error">{modo.error.message}</Alert>;
  if (!modo.data?.Disponivel) return null;
  const travado = ocupado || acao.isPending;
  return (
    <Paper variant="outlined" sx={{ p: 2, mb: 2 }}>
      <Stack spacing={1.5}>
        <Stack
          direction="row"
          sx={{ alignItems: "center", justifyContent: "space-between" }}
        >
          <Typography variant="h3">
            PostgreSQL · {nativo ? "Windows nativo" : "Docker"}
          </Typography>
          <Button disabled={travado} onClick={() => acao.mutate("modo")}>
            {nativo ? "Usar Docker" : "Usar Windows nativo"}
          </Button>
        </Stack>
        {nativo ? (
          <>
            <Typography variant="body2">
              Use o 18 para importar arquivos e explorar o banco. Para
              atualizar, instale também a série da origem e a do destino. Use
              Docker para PGDATA ou outras séries.
            </Typography>
            <Stack
              direction="row"
              sx={{ alignItems: "center", gap: 1, flexWrap: "wrap" }}
            >
              <TextField
                select
                label="PostgreSQL para Windows x64"
                sx={{ minWidth: 280 }}
                value={selecionado ? serie : ""}
                disabled={travado}
                onChange={(e) => escolher(e.target.value)}
              >
                {versoes.data?.map((v) => (
                  <MenuItem key={v.Serie} value={v.Serie}>
                    {v.Suporte} · {v.Imagem ? "Instalado" : "Disponível"}
                  </MenuItem>
                ))}
              </TextField>
              {selecionado && !selecionado.Imagem && (
                <>
                  <Button
                    disabled={travado}
                    variant="contained"
                    onClick={() => acao.mutate("baixar")}
                  >
                    Instalar PostgreSQL {serie}
                  </Button>
                  <Button disabled={travado} onClick={() => acao.mutate("zip")}>
                    Importar ZIP da EDB
                  </Button>
                </>
              )}
            </Stack>
            {selecionado && !selecionado.Imagem && (
              <Typography variant="caption">
                Para scripts SQL, instale também o cliente da série 18. Usa o
                pacote incluído ou baixa da EDB. O 9.3 também requer o Visual
                C++ 2010 SP1 x64 da Microsoft.
              </Typography>
            )}
            <Alert severity="warning">
              Use apenas backups confiáveis. O servidor local usa 127.0.0.1 e
              autenticação privada. A restauração pode executar código no
              Windows. Fechar o aplicativo para os servidores e preserva os
              dados.
            </Alert>
          </>
        ) : (
          <Typography variant="body2">
            Os próximos ambientes serão criados em contêineres Linux. A troca de
            modo não converte ambientes existentes.
          </Typography>
        )}
        {op && !op.Origem && (
          <>
            <Typography role="status">
              {op.Destino} · {op.Eventos.at(-1)}
            </Typography>
            {!op.Fim && (
              <>
                <LinearProgress />
                <Button onClick={() => acao.mutate("cancelar")}>
                  Cancelar instalação
                </Button>
              </>
            )}
            {op.Erro && <Alert severity="error">{op.Erro}</Alert>}
          </>
        )}
        {(versoes.error || acao.error) && (
          <Alert severity="error">
            {(versoes.error || acao.error)?.message}
          </Alert>
        )}
      </Stack>
    </Paper>
  );
}
