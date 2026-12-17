import { desktop, chamar, local } from "./desktop";
import { QueryClient, useQuery } from "@tanstack/react-query";
export const cliente = new QueryClient({
  defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false } },
});
let chave = "";
export function autenticar(valor: string) {
  chave = valor;
}
export function cabecalho() {
  return { Authorization: "Bearer " + chave };
}
export async function api<T>(
  rota: string,
  corpo?: unknown,
  metodo = corpo ? "POST" : "GET",
  confirmar = "",
): Promise<T> {
  if (desktop) return chamar<T>(rota, corpo, metodo, confirmar);
  const r = await fetch("/api/" + rota, {
    method: metodo,
    headers: {
      ...cabecalho(),
      "Content-Type": "application/json",
      "X-Confirmar": confirmar,
    },
    body: corpo ? JSON.stringify(corpo) : undefined,
  });
  const dados = await r.json();
  if (!r.ok)
    throw Error(dados.erro || "Não foi possível concluir a solicitação");
  return dados;
}
export type Conexao = {
  ID: string;
  Nome: string;
  Descricao: string;
  Banco: string;
  Host: string;
  Porta: number;
  Esquema: string;
  SSL: string;
  Usuario: string;
  Papel: string;
  Ambiente: string;
  Versao: string;
  Teste: string;
  Estado: string;
};
export type Op<T = unknown> = {
  ID: string;
  Tipo: string;
  Origem: string;
  Destino: string;
  Estado: string;
  Inicio: string;
  Fim: string | null;
  Erro: string;
  Eventos: string[];
  Responsavel: string;
  Resultado: T;
};
export function consulta<T>(rota: string, ativa = true, intervalo?: number) {
  return useQuery({
    queryKey: [rota],
    queryFn: () => api<T>(rota),
    enabled: ativa,
    refetchInterval: intervalo,
  });
}
export function conexoes() {
  return consulta<Conexao[]>("connections", true, 30000);
}
export function operacoes() {
  return consulta<Op[]>("operations", true, 7000);
}
export function atualizar() {
  return cliente.invalidateQueries();
}
export const data = (valor: string) =>
  valor ? new Date(valor).toLocaleString("pt-BR") : "—";
export function duracao(o: Op) {
  return (
    (
      ((o.Fim ? Date.parse(o.Fim) : Date.now()) - Date.parse(o.Inicio)) /
      1000
    ).toFixed(1) + " s"
  );
}
export const nomes: Record<string, string> = {
  "importar-backup": "Importação de backup",
  "restaurar-backup": "Restauração isolada",
  Pending: "Na fila",
  Preparing: "Preparando",
  Validating: "Validando",
  Running: "Em execução",
  Completed: "Concluída",
  CompletedWithWarnings: "Com avisos",
  Failed: "Falhou",
  RecoveryRequired: "Exige revisão",
  Cancelled: "Cancelada",
  CancelRequested: "Cancelamento solicitado",
  Compatible: "Compatível",
  Incompatible: "Incompatível",
  Warning: "Atenção",
  ManualInterventionRequired: "Intervenção manual",
  NotChecked: "Não verificado",
  up: "Aplicação",
  down: "Reversão",
  baseline: "Baseline",
  "repair-pending": "Reparo · revertida",
  "repair-applied": "Reparo · aplicada",
  applied: "Aplicada",
  pending: "Pendente",
  dirty: "Incompleta",
  upgrade: "Atualização",
  planejar: "Planejamento",
  inspecionar: "Inspeção",
  comparar: "Comparação",
  validar: "Validação",
  aplicar: "Alteração de schema",
  transferir: "Transferência",
  conferir: "Pré-requisitos",
  backup: "Verificação de backup",
  revalidar: "Validação de destino",
};
export async function iniciar(p: object) {
  const op = await api<Op>("operations", p);
  await atualizar();
  return op.ID;
}
export function baixar(nome: string, texto: string) {
  if (desktop) {
    void local().Exportar(nome, texto);
    return;
  }
  const a = document.createElement("a");
  a.href = URL.createObjectURL(
    new Blob([texto], { type: "text/plain;charset=utf-8" }),
  );
  a.download = nome;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}
