import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { TextField, Checkbox, FormControlLabel } from "@mui/material";
import { Expansivel, Estado } from "./comum";
const schema = z.string().refine((v) => !!v.trim(), "Informe o schema.");
const regras = z
  .object({
    Origem: z.string().min(1, "Selecione a origem."),
    Destino: z.string().min(1, "Selecione o destino."),
    EsquemaOrigem: schema,
    EsquemaDestino: schema,
  })
  .refine((v) => v.Origem !== v.Destino, {
    path: ["Destino"],
    message: "Selecione uma conexão diferente.",
  });
import { useState } from "react";
import { Button, Alert } from "@mui/material";
import { Link, useNavigate } from "react-router-dom";
import { Perfil, Confirmar, Titulo, Retorno } from "./comum";
import { conexoes, iniciar } from "./api";
import { acompanhar } from "./operacoes";
import { ddl, type Objeto } from "./explorar";
type Diferenca = {
  Nome: string;
  Origem?: Objeto;
  Destino?: Objeto;
  Estado: string;
  Passos: string[];
};
type Comparacao = {
  Objetos: Diferenca[];
  Assinatura: string;
  Passos: string[];
};
export default function Dados({
  admin,
  transferencia,
}: {
  admin: boolean;
  transferencia: boolean;
}) {
  const {
      watch,
      setValue,
      handleSubmit,
      formState: { errors, isSubmitting },
    } = useForm<z.infer<typeof regras>>({
      resolver: zodResolver(regras),
      defaultValues: {
        Origem: "",
        Destino: "",
        EsquemaOrigem: "public",
        EsquemaDestino: "public",
      },
    }),
    p = watch(),
    [id, salvar] = useState(""),
    [tabelas, selecionar] = useState<string[]>([]),
    [erro, falha] = useState(""),
    [filtro, buscar] = useState("");
  function campo(k: keyof typeof p, v: string) {
    setValue(k, v, { shouldValidate: true });
    salvar("");
    selecionar([]);
  }
  const q = acompanhar<Comparacao>(id),
    op = q.op,
    v = op?.Resultado,
    ir = useNavigate(),
    perfis = conexoes().data,
    destino = perfis?.find((c) => c.ID === p.Destino)?.Nome || "";
  const lista =
    v?.Objetos.filter(
      (d) =>
        (!transferencia || d.Origem?.Tipo === "Tabela") &&
        d.Nome.toLowerCase().includes(filtro.toLowerCase()),
    ) || [];
  return (
    <>
      <Titulo
        nome={transferencia ? "Transferências" : "Comparar schemas"}
        descricao={
          transferencia
            ? "COPY em uma transação, na ordem de seleção. Apenas tabelas equivalentes com destino vazio."
            : "Compare os objetos e revise as alterações antes de aplicar."
        }
      />
      <section>
        <div className="dupla">
          {(["Origem", "Destino"] as const).map((k) => (
            <div key={k}>
              <Perfil
                rotulo={k}
                valor={p[k]}
                desativado={isSubmitting}
                erro={errors[k]?.message}
                mudar={(v) => campo(k, v)}
              />
              <TextField
                fullWidth
                sx={{ mt: 2 }}
                disabled={isSubmitting}
                error={!!errors[`Esquema${k}`]}
                helperText={errors[`Esquema${k}`]?.message}
                label={"Schema de " + k.toLowerCase()}
                value={p[`Esquema${k}`]}
                onChange={(e) => campo(`Esquema${k}`, e.target.value)}
              />
            </div>
          ))}
        </div>
        <div className="acoes">
          <Button
            variant="contained"
            loading={isSubmitting}
            disabled={!admin || (!!id && !op?.Fim && !q.error)}
            onClick={handleSubmit(async () => {
              salvar("");
              try {
                falha("");
                selecionar([]);
                salvar(await iniciar({ ...p, Tipo: "comparar" }));
              } catch (e) {
                falha(e instanceof Error ? e.message : String(e));
              }
            })}
          >
            {transferencia ? "Ver tabelas" : "Comparar"}
          </Button>
          {id && <Link to={"/operacoes/" + id}>Ver operação</Link>}
        </div>
        {q.atual && <Estado valor={q.atual.Estado} />}
        <Retorno q={q} />
        {(erro || op?.Erro) && (
          <Alert severity="error">{erro || op?.Erro}</Alert>
        )}
      </section>
      {v && (
        <section>
          <TextField
            label="Filtrar objetos"
            value={filtro}
            onChange={(e) => buscar(e.target.value)}
          />

          <p>
            {lista.length} objetos · exibição limitada a 200 resultados por
            filtro
          </p>
          {lista.slice(0, 200).map((d) =>
            transferencia && d.Origem ? (
              <div key={d.Nome} className="linha">
                <FormControlLabel
                  label={d.Nome}
                  control={
                    <Checkbox
                      disabled={d.Estado !== "Igual"}
                      checked={tabelas.includes(d.Origem.Nome)}
                      onChange={(e) =>
                        selecionar(
                          e.target.checked
                            ? [...tabelas, d.Origem!.Nome]
                            : tabelas.filter((t) => t !== d.Origem!.Nome),
                        )
                      }
                    />
                  }
                />
                {d.Estado} ·{" "}
                {d.Origem.Linhas < 0
                  ? "Sem estimativa"
                  : d.Origem.Linhas + " linhas estimadas"}{" "}
                · {d.Origem.Bytes} bytes
              </div>
            ) : (
              <Expansivel
                key={d.Nome}
                titulo={
                  <>
                    {d.Nome}
                    <Estado valor={d.Estado} />
                  </>
                }
              >
                <div className="dupla">
                  {[d.Origem, d.Destino].map((o, i) => (
                    <pre key={i}>
                      {o
                        ? [ddl(o), ...(o.Indices || [])].join("\n")
                        : "Ausente"}
                    </pre>
                  ))}
                </div>
              </Expansivel>
            ),
          )}
          {!transferencia && (
            <>
              <h2>Plano de alterações</h2>
              <p>
                Apenas colunas simples opcionais. Outros objetos exigem revisão
                manual.
              </p>
              <pre>{v.Passos.join("\n") || "Sem alterações automáticas."}</pre>
            </>
          )}
          <Confirmar
            desativado={
              !admin || !(transferencia ? tabelas.length : v.Passos.length)
            }
            perfis={[p.Origem, p.Destino].map((id) =>
              perfis?.find((c) => c.ID === id),
            )}
            titulo={transferencia ? "Iniciar transferência" : "Aplicar adições"}
            frase={destino}
            acao={async () =>
              ir(
                "/operacoes/" +
                  (await iniciar({
                    ...p,
                    Tipo: transferencia ? "transferir" : "aplicar",
                    Tabelas: tabelas,
                    Plano: v.Assinatura,
                    Confirmacao: destino,
                  })),
              )
            }
          >
            <p>
              Schemas {p.EsquemaOrigem} → {p.EsquemaDestino}. Confirme o backup
              e a janela de manutenção. Esta ação bloqueia tabelas do destino.
            </p>
            <pre>{(transferencia ? tabelas : v.Passos).join("\n")}</pre>
          </Confirmar>
        </section>
      )}
    </>
  );
}
