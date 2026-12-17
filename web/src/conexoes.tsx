import { useState } from "react";
import {
  Button,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  Alert,
} from "@mui/material";
import { DataGrid, type GridColDef } from "@mui/x-data-grid";
import { ptBR } from "@mui/x-data-grid/locales";
import { Plus } from "lucide-react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { api, atualizar, conexoes, data, type Conexao } from "./api";
import { Estado, Retorno, Titulo, Confirmar } from "./comum";
import { Link } from "react-router-dom";
type Entrada = Omit<Conexao, "ID" | "Estado" | "Teste" | "Versao"> & {
  Senha: string;
};
const nome = z.string().regex(/^[A-Za-z_][A-Za-z0-9_-]{0,62}$/);
const regras = z.object({
  Nome: nome,
  Host: z.string().min(1),
  Porta: z.number().int().min(1).max(65535),
  Usuario: nome,
  Banco: nome,
  Esquema: nome,
});
function Formulario({ c, fechar }: { c?: Conexao; fechar: () => void }) {
  const [erro, falha] = useState("");
  const { register, handleSubmit, formState } = useForm<Entrada>({
    defaultValues: {
      Porta: 5432,
      Esquema: "public",
      SSL: "verify-full",
      Papel: "Ambos",
      Ambiente: "Desenvolvimento",
      ...c,
    },
  });
  return (
    <Dialog open onClose={fechar}>
      <form
        onSubmit={handleSubmit(async (v) => {
          if (!regras.safeParse(v).success) {
            falha(
              "Use identificadores simples, sem espaços ou acentos. Confira host e porta.",
            );
            return;
          }
          const campos = Object.fromEntries(
            Object.entries(v).filter(
              ([k]) => !["ID", "Estado", "Teste", "Versao"].includes(k),
            ),
          );
          try {
            await api(
              "connections" + (c ? "/" + c.ID : ""),
              campos,
              c ? "PUT" : "POST",
            );
            await atualizar();
            fechar();
          } catch (e) {
            falha(String(e));
          }
        })}
      >
        <DialogTitle>
          {c ? "Editar conexão" : "Nova conexão"} · PostgreSQL
        </DialogTitle>
        <DialogContent>
          <div className="campos">
            {(
              [
                "Nome",
                "Descricao",
                "Host",
                "Porta",
                "Banco",
                "Esquema",
                "Usuario",
                "Senha",
              ] as const
            ).map((k) => (
              <label key={k}>
                {k === "Usuario"
                  ? "Usuário"
                  : k === "Descricao"
                    ? "Descrição"
                    : k}
                <input
                  type={
                    k === "Senha"
                      ? "password"
                      : k === "Porta"
                        ? "number"
                        : "text"
                  }
                  required={k !== "Descricao" && !(k === "Senha" && c)}
                  autoComplete={k === "Senha" ? "new-password" : "off"}
                  {...register(k, { valueAsNumber: k === "Porta" })}
                />
              </label>
            ))}
            <label>
              Ambiente
              <select {...register("Ambiente")}>
                {["Desenvolvimento", "Homologação", "Produção"].map((n) => (
                  <option key={n}>{n}</option>
                ))}
              </select>
            </label>
            <label>
              Papel
              <select {...register("Papel")}>
                <option>Ambos</option>
                <option>Origem</option>
                <option>Destino</option>
              </select>
            </label>
            <label>
              SSL
              <select {...register("SSL")}>
                <option value="verify-full">Verificar certificado</option>
                <option value="disable">Sem TLS · loopback</option>
              </select>
            </label>
          </div>
          {c && (
            <p>
              Deixe a senha vazia para mantê-la se o servidor, usuário e SSL
              continuarem iguais.
            </p>
          )}
          {erro && <Alert severity="error">{erro}</Alert>}
        </DialogContent>
        <DialogActions>
          <Button onClick={fechar}>Cancelar</Button>
          <Button
            variant="contained"
            type="submit"
            disabled={formState.isSubmitting}
          >
            Salvar conexão
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}
export default function Conexoes({ admin }: { admin: boolean }) {
  const q = conexoes(),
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
      width: 240,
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
                const v = await api<Conexao>(
                  "connections/" + c.ID + "/test",
                  {},
                );
                if (v.Estado === "Falha")
                  falha(
                    "Não foi possível conectar. Confira o servidor, as credenciais e o TLS.",
                  );
                await atualizar();
              } catch (e) {
                falha(String(e));
              } finally {
                teste("");
              }
            }}
          >
            {ativo === c.ID ? "Testando" : "Testar"}
          </Button>
          <Button onClick={() => editar(c)}>Editar</Button>
          <Confirmar
            titulo="Excluir"
            frase={c.Nome}
            acao={async () => {
              await api("connections/" + c.ID, undefined, "DELETE", c.Nome);
              await atualizar();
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
      <Retorno q={q} />
      {erro && <Alert severity="error">{erro}</Alert>}
      <div style={{ height: 525 }}>
        <DataGrid
          localeText={ptBR.components.MuiDataGrid.defaultProps.localeText}
          rows={q.data ?? []}
          columns={colunas}
          getRowId={(c) => c.ID}
          density="compact"
          showToolbar
          disableRowSelectionOnClick
        />
      </div>
      {form !== undefined && (
        <Formulario c={form ?? undefined} fechar={() => editar(undefined)} />
      )}
    </>
  );
}
