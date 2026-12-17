import { useState } from "react";
import {
  Button,
  MenuItem,
  TextField,
  Stack,
  Typography,
  Snackbar,
  Alert,
} from "@mui/material";
import { DataGrid, type GridColDef } from "@mui/x-data-grid";
import { ptBR } from "@mui/x-data-grid/locales";
import { Plus } from "lucide-react";
import { Controller, useForm } from "react-hook-form";
import { z } from "zod";
import { api, atualizar, conexoes, data, type Conexao } from "./api";
import { Estado, Retorno, Titulo, Confirmar } from "./comum";
import { Link, useSearchParams } from "react-router-dom";
import { zodResolver } from "@hookform/resolvers/zod";
import { CampoSenha, DialogoFormulario } from "./dialogos";
import { Expansivel } from "./comum";
const nome = z
  .string()
  .regex(
    /^[A-Za-z_][A-Za-z0-9_-]{0,62}$/,
    "Comece com uma letra ou _. Use até 63 letras sem acento, números, _ ou hífen.",
  );
function esquema(c?: Conexao) {
  return z
    .object({
      Nome: nome,
      Banco: nome,
      Usuario: nome,
      Esquema: nome,
      Descricao: z.string(),
      Host: z
        .string()
        .refine(
          (v) => /^[a-zA-Z0-9.-]+$/.test(v) || z.ipv6().safeParse(v).success,
          "Informe o host ou IP sem protocolo ou porta.",
        ),
      Porta: z
        .number({ error: "Informe uma porta numérica." })
        .int("Use um número inteiro.")
        .min(1, "A porta deve ser positiva.")
        .max(65535, "A porta máxima é 65535."),
      Senha: z.string(),
      SSL: z.enum(["verify-full", "disable"]),
      Ambiente: z.string().min(1, "Escolha o ambiente."),
      Papel: z.enum(["Origem", "Destino", "Ambos"]),
    })
    .superRefine((v, ctx) => {
      if (
        !v.Senha &&
        (!c ||
          v.Host !== c.Host ||
          v.Porta !== c.Porta ||
          v.Usuario !== c.Usuario ||
          v.SSL !== c.SSL)
      )
        ctx.addIssue({
          code: "custom",
          path: ["Senha"],
          message: "Informe a senha para este servidor e usuário.",
        });
      if (
        v.SSL === "disable" &&
        !(
          v.Host === "::1" ||
          (v.Host.startsWith("127.") && z.ipv4().safeParse(v.Host).success)
        )
      )
        ctx.addIssue({
          code: "custom",
          path: ["Host"],
          message:
            "Sem TLS, use um IP local como 127.0.0.1 ou ::1. Para outro host, ative TLS.",
        });
    });
}
async function verificar(id: string) {
  const v = await api<Conexao>("connections/" + id + "/test", {});
  await atualizar();
  if (v.Estado !== "Disponível")
    throw Error(
      "Não foi possível conectar. Confira a disponibilidade do servidor, o usuário, a senha e o TLS.",
    );
  return "Conexão estabelecida · PostgreSQL " + v.Versao;
}
function Formulario({
  c,
  fechar,
}: {
  c?: Conexao;
  fechar: (msg?: string) => void;
}) {
  const [erro, falha] = useState(""),
    [sucesso, mostrar] = useState(""),
    [teste, testar] = useState(false);
  const regras = esquema(c);
  type Entrada = z.infer<typeof regras>;
  const {
    control,
    handleSubmit,
    formState: { isSubmitting, isDirty },
  } = useForm<Entrada>({
    resolver: zodResolver(regras),
    defaultValues: {
      Nome: c?.Nome ?? "",
      Host: c?.Host ?? "",
      Usuario: c?.Usuario ?? "",
      Descricao: c?.Descricao ?? "",
      Banco: c?.Banco ?? "",
      Senha: "",
      Porta: c?.Porta ?? 5432,
      Esquema: c?.Esquema ?? "public",
      SSL: c?.SSL === "disable" ? "disable" : "verify-full",
      Papel:
        c?.Papel === "Origem" || c?.Papel === "Destino" ? c.Papel : "Ambos",
      Ambiente: c?.Ambiente || "Desenvolvimento",
    },
  });
  const ocupado = isSubmitting || teste;
  const rotulos = {
    Usuario: "Usuário",
    Nome: "Nome da conexão",
    Descricao: "Descrição",
    Host: "Host",
    Porta: "Porta",
    Esquema: "Schema padrão",
    Banco: "Banco de dados",
    Senha: "Senha",
    SSL: "TLS",
    Papel: "Papel",
    Ambiente: "Ambiente",
  };
  function campo(k: keyof Entrada, opcoes?: string[]) {
    return (
      <Controller
        control={control}
        name={k}
        render={({ field: { ref, ...dados }, fieldState: { error } }) => {
          const props = {
            ...dados,
            inputRef: ref,
            label: rotulos[k],
            fullWidth: true,
            disabled: ocupado,
            error: !!error,
            required: k !== "Descricao" && !(c && k === "Senha"),
            helperText: error?.message,
          };
          if (k === "Senha")
            return (
              <CampoSenha
                {...props}
                autoComplete="new-password"
                helperText={
                  error?.message ||
                  (c
                    ? "Deixe em branco para manter a senha se o acesso não mudou."
                    : undefined)
                }
              />
            );
          return (
            <TextField
              {...props}
              select={!!opcoes}
              autoComplete="off"
              type={k === "Porta" ? "number" : "text"}
              value={Number.isNaN(dados.value) ? "" : dados.value}
              onChange={(e) =>
                dados.onChange(
                  k === "Porta"
                    ? (e.target as HTMLInputElement).valueAsNumber
                    : e.target.value,
                )
              }
            >
              {opcoes?.map((v) => (
                <MenuItem key={v} value={v}>
                  {v === "disable"
                    ? "Desativado · apenas IP local"
                    : v === "verify-full"
                      ? "Verificar certificado e host"
                      : v}
                </MenuItem>
              ))}
            </TextField>
          );
        }}
      />
    );
  }
  return (
    <DialogoFormulario
      titulo={(c ? "Editar conexão" : "Nova conexão") + " · PostgreSQL"}
      alterado={isDirty}
      ocupado={ocupado}
      fechar={() => fechar()}
      enviar={handleSubmit(async (v) => {
        if (ocupado) return;
        try {
          falha("");
          await api(
            "connections" + (c ? "/" + c.ID : ""),
            v,
            c ? "PUT" : "POST",
          );
          await atualizar();
          fechar("Conexão salva. Use Testar para verificar o acesso.");
        } catch (e) {
          falha(e instanceof Error ? e.message : String(e));
        }
      })}
      acoes={
        <>
          <Button
            disabled={!c || isDirty || ocupado}
            loading={teste}
            onClick={async () => {
              if (!c) return;
              testar(true);
              mostrar("");
              falha("");
              try {
                mostrar(await verificar(c.ID));
              } catch (e) {
                falha(e instanceof Error ? e.message : String(e));
              } finally {
                testar(false);
              }
            }}
          >
            Testar conexão
          </Button>
          <Button
            disabled={ocupado}
            loading={isSubmitting}
            type="submit"
            variant="contained"
          >
            Salvar conexão
          </Button>
        </>
      }
    >
      <Stack spacing={1.6}>
        <Typography variant="h3">Identificação</Typography>
        <div className="campos">
          {campo("Nome")}
          {campo("Ambiente", ["Desenvolvimento", "Homologação", "Produção"])}
          {campo("Descricao")}
          {campo("Papel", ["Ambos", "Origem", "Destino"])}
        </div>
        <Typography variant="h3">Servidor</Typography>
        <div className="campos">
          {campo("Host")}
          {campo("Porta")}
          {campo("Banco")}
          {campo("Esquema")}
        </div>
        <Typography variant="h3">Autenticação</Typography>
        <div className="campos">
          {campo("Usuario")}
          {campo("Senha")}
        </div>
        <Expansivel titulo="Configurações avançadas · TLS">
          {campo("SSL", ["verify-full", "disable"])}
          <Typography variant="body2">
            Mantenha a verificação para servidores remotos. Sem TLS, informe
            127.0.0.1 ou ::1 no host.
          </Typography>
        </Expansivel>
        {(!c || isDirty) && (
          <Typography variant="body2">
            Salve a conexão antes de testar o acesso.
          </Typography>
        )}
        {erro && <Alert severity="error">{erro}</Alert>}
        {sucesso && !isDirty && <Alert severity="success">{sucesso}</Alert>}
      </Stack>
    </DialogoFormulario>
  );
}
export default function Conexoes({ admin }: { admin: boolean }) {
  const [parametros] = useSearchParams();
  const [msg, avisar] = useState(""),
    q = conexoes(),
    [form, editar] = useState<Conexao | null>(),
    [erro, falha] = useState(""),
    [ativo, teste] = useState("");
  const colunas: GridColDef<Conexao>[] = [
    {
      field: "Nome",
      headerName: "Conexão",
      width: 165,
      renderCell: ({ row: c }) => (
        <Link to={"/explorar?id=" + c.ID}>{c.Nome}</Link>
      ),
    },
    {
      field: "Estado",
      width: 155,
      renderCell: ({ value }) => <Estado valor={value} />,
    },
    { field: "Banco", width: 120 },
    { field: "Host", width: 145 },
    { field: "Porta", width: 75 },
    { field: "Versao", headerName: "PostgreSQL", width: 120 },
    { field: "Papel" },
    { field: "Ambiente", width: 155 },
    {
      field: "Teste",
      headerName: "Último teste",
      width: 180,
      valueFormatter: (v) => data(v),
    },
    { field: "Descricao", headerName: "Descrição", width: 190 },
  ];
  if (admin)
    colunas.splice(2, 0, {
      field: "acoes",
      headerName: "Ações",
      width: 330,
      sortable: false,
      filterable: false,
      renderCell: ({ row: c }) => (
        <>
          <Button
            disabled={!!ativo}
            onClick={async () => {
              falha("");
              teste(c.ID);
              try {
                avisar(await verificar(c.ID));
              } catch (e) {
                falha(e instanceof Error ? e.message : String(e));
              } finally {
                teste("");
              }
            }}
          >
            {ativo === c.ID ? "Testando" : "Testar"}
          </Button>
          <Button onClick={() => editar(c)}>Editar</Button>
          <Confirmar
            titulo="Excluir conexão"
            perfis={[c]}
            frase={c.Nome}
            acao={async () => {
              await api("connections/" + c.ID, undefined, "DELETE", c.Nome);
              await atualizar();
              avisar("Conexão excluída.");
            }}
          >
            <p>
              Remove o cadastro e a credencial local. O banco externo é
              preservado.
            </p>
          </Confirmar>
        </>
      ),
    });
  return (
    <>
      <Titulo
        nome="Conexões"
        descricao="Gerencie o acesso aos bancos PostgreSQL."
      >
        {admin && (
          <Button
            variant="contained"
            onClick={() => editar(null)}
            startIcon={<Plus size={16} />}
          >
            Nova conexão
          </Button>
        )}
      </Titulo>
      <Snackbar open={!!msg} onClose={() => avisar("")} message={msg} />
      {parametros.get("id") && (
        <Link to="/conexoes">Mostrar todas as conexões</Link>
      )}
      <Retorno q={q} />
      {erro && <Alert severity="error">{erro}</Alert>}
      <div style={{ height: 525 }}>
        <DataGrid
          key={parametros.get("id") || "todos"}
          loading={q.isLoading}
          aria-label="Conexões PostgreSQL"
          localeText={ptBR.components.MuiDataGrid.defaultProps.localeText}
          rows={
            q.data?.filter(
              (c) => !parametros.get("id") || parametros.get("id") === c.ID,
            ) ?? []
          }
          columns={colunas}
          getRowId={(c) => c.ID}
          density="compact"
          showToolbar
          disableRowSelectionOnClick
        />
      </div>
      {form !== undefined && (
        <Formulario
          c={form ?? undefined}
          fechar={(m) => {
            editar(undefined);
            if (m) avisar(m);
          }}
        />
      )}
    </>
  );
}
